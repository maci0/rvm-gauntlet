package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/execctx"
	"github.com/maci0/rvm-gauntlet/internal/remote"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

const (
	// maxAgySettingsBytes caps agy settings.json reads in
	// trustAgyWorkspace: the file is read on every launch, so unbounded
	// would buffer a runaway/corrupt file whole each time.
	maxAgySettingsBytes = 1 << 20
	// maxTrustedWorkspaces bounds the trustedWorkspaces list
	// trustAgyWorkspace grows by one entry per session dir and never
	// shrinks (Release leaves entries; the dirs are rm'd but the trust
	// stays). Past the cap a new trust fails loudly instead of the
	// settings file growing without bound across launches.
	maxTrustedWorkspaces = 1024
	// maxAgyLogBytes caps the tail of an agy log Status reads: the CLI log
	// grows for the agent's whole life (a long session's TUI traffic) and
	// Status only searches it for two refusal markers, so reading it whole
	// on every ls/status poll buffers the whole file each time. The tail
	// window keeps the markers (written at refusal, near the end the log
	// is read after) while bounding the read; a marker scrolled past the
	// window reports as the (harmless) plain running state.
	maxAgyLogBytes = 1 << 20
	// tmuxTimeout bounds one local tmux call; without it a hung tmux blocks status/ls forever.
	tmuxTimeout = 10 * time.Second
	// agyWaitS is a 9-minute sleep, the longest single wait measured to work on Antigravity.
	agyWaitS = 540
	agyModel = "gemini-4-neon-low"
	// maxTmuxOutputBytes caps one tmux call's stdout (capture-pane -S -200
	// is the largest; this leaves generous headroom over 200 lines).
	maxTmuxOutputBytes = 1 << 20
	// tmuxWaitDelay bounds Run's wait for the output pipes after the tmux
	// client exits or ctx cancels: a helper inheriting the pipes must not
	// hold the call (status/ls) past tmuxTimeout. Same bound as execctx.
	tmuxWaitDelay = 5 * time.Second
)

type agy struct{}

func init() {
	Register("agy", func(map[string]string) (Backend, error) { return agy{}, nil })
}

func (agy) Cloud() bool { return true }

// Workdir: Antigravity environments start without the repo; setup clones it here.
func (agy) Workdir() string { return remote.SessionDir + "/{repo}" }

func (a agy) Provision(ctx context.Context, s *session.Session, env Env) error {
	err := provisionCloud(ctx, a, s, env, agyWaitS, a.launch)
	if err != nil && strings.Contains(err.Error(), "no tailcat address") {
		// seen 2026-12-07: "I can't start an SSH server or reverse tunnel (such as tailcat) to expose this VM"
		return fmt.Errorf("%w; Antigravity's agent has declined to start the SSH server before, check its reply in agy /resume", err)
	}
	return err
}

func tmuxName(s *session.Session) string { return "rvm-" + s.ID }

// userCacheDir mirrors cli.cacheDir's platform fallback without its
// XDG handling (agyLog already handled XDG above): os.UserCacheDir on
// the normal path, and on the blank-XDG path the same HomeDir-based
// defaults cacheDir uses (~/Library/Caches on darwin, $LocalAppData
// on windows when absolute, else ~/.cache).
func userCacheDir() (string, error) {
	if v, err := os.UserCacheDir(); err == nil && v != "" {
		return v, nil
	}
	home, err := textbound.HomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Caches"), nil
	case "windows":
		if d := strings.Trim(os.Getenv("LocalAppData"), " \t\r\n"); d != "" && filepath.IsAbs(d) {
			return d, nil
		}
	}
	return filepath.Join(home, ".cache"), nil
}

// agyLog is the CLI log of a session's agy, where refusals show reliably: the TUI redraws over its
// error lines, so the pane does not. The cache root mirrors cli.cacheDir's
// XDG_CACHE_HOME rule (path env: ASCII-trimmed, blank counts as unset) and
// its refusals: a relative XDG_CACHE_HOME or a missing home errors here
// instead of silently routing the log to the temp dir while every other
// cache file lands in the real cache dir (status would then read the
// wrong file and report Unknown for a refused agent).
func agyLog(s *session.Session) (string, error) {
	d, err := rvmCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "rvm-gauntlet", "agy", s.ID+".log"), nil
}

// rvmCacheDir is the cache root agyLog and the grok environment lock
// share: an absolute $XDG_CACHE_HOME, else the platform cache dir.
func rvmCacheDir() (string, error) {
	if v := strings.Trim(os.Getenv("XDG_CACHE_HOME"), " \t\r\n"); v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("path in $XDG_CACHE_HOME is relative")
		}
		return v, nil
	}
	// Blank counts as unset: use the platform cache dir (like
	// cli.cacheDir), not a hardcoded ~/.cache -- on macOS/Windows
	// that would split this log from every other cache file.
	return userCacheDir()
}

// launch runs the agy TUI in a detached local tmux session: remote agents have no print or ACP mode
// ("--remote-agent does not support --print yet"), and tmux keeps the conversation open after we exit.
func (agy) launch(ctx context.Context, s *session.Session, prompt string) error {
	for _, bin := range []string{"agy", "tmux"} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s not found: %w", bin, err)
		}
	}
	if err := trustAgyWorkspace(s.Dir); err != nil {
		return err
	}
	logPath, err := agyLog(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return err
	}
	s.Agent = tmuxName(s)
	// Bounded like every other tmux call: a hung tmux server must not pin launch forever.
	lctx, cancel := context.WithTimeout(ctx, tmuxTimeout)
	defer cancel()
	// argv form: tmux runs the command without a shell, so the prompt needs no quoting
	// execctx.Command, not the raw equivalent: on timeout the group kill
	// reaps the tmux client with any helper it spawned, and WaitDelay
	// bounds Run's pipe wait past the deadline (tmuxWaitDelay, set here
	// because it can differ from execctx's bound).
	c := execctx.Command(lctx, "tmux", "new-session", "-d", "-s", "="+s.Agent, "-c", s.Dir, "--",
		"agy", "--remote-agent", "--model", agyModel, "--dangerously-skip-permissions",
		"--log-file", logPath, "-i", prompt)
	c.WaitDelay = tmuxWaitDelay
	var out bytes.Buffer
	outW := textbound.NewBoundedWriter(&out, textbound.ErrorSnippetBytes)
	c.Stdout, c.Stderr = outW, outW
	if err := c.Run(); err != nil {
		// A rerun (ambiguous launch failure, double-launch) finds its own
		// session already live: tmux refuses the duplicate name. That
		// session carries this run's prompt, so convergence is success —
		// failing would leak the first agent against the plan limit with
		// the session file naming a launch that "failed". Verify over
		// has-session rather than trusting the error text. A cold tmux
		// server can also fail the first has-session while new-session
		// creates the session racily (server still starting), so the
		// adopt check retries briefly on a fresh context — the launch
		// ctx may already be spent, and re-running has-session on it
		// would miss the live session and report a spurious failure.
		if adoptLaunchedSession(ctx, s) {
			return nil
		}
		if oerr := outW.Err(); oerr != nil {
			err = errors.Join(err, oerr)
		}
		if out.Len() > 0 {
			// Snippet+RedactHome like every shareable error: raw tmux
			// output can carry controls and the -c workspace path
			// ($HOME-prefixed s.Dir) into pasted bug reports.
			return fmt.Errorf("tmux: %w: %s", err, textbound.RedactHome(textbound.Snippet(out.String())))
		}
		return fmt.Errorf("tmux: %w", err)
	}
	if oerr := outW.Err(); oerr != nil {
		return fmt.Errorf("tmux: %w", oerr)
	}
	return nil
}

// adoptLaunchedSession reports whether tmux already holds this launch's
// session after new-session failed. It retries has-session briefly on
// fresh timeout contexts: a first launch against a cold tmux server can
// fail new-session (server starting) yet have created the session racily,
// and the launch ctx deadline may already be spent — reusing it would
// miss the live session. Bounded (3 tries, tmuxTimeout each via tmux());
// a proven absence (exit 1) stops early instead of burning all tries.
func adoptLaunchedSession(ctx context.Context, s *session.Session) bool {
	for range 3 {
		actx, cancel := context.WithTimeout(ctx, tmuxTimeout)
		_, err := tmux(actx, "has-session", "-t", "="+s.Agent)
		cancel()
		if err == nil {
			return true
		}
		if tmuxAbsent(err) {
			return false
		}
	}
	return false
}

// trustAgyWorkspace adds dir to agy's trusted workspaces, so the CLI starts without a trust prompt.
func trustAgyWorkspace(dir string) error {
	home, herr := textbound.HomeDir()
	if herr != nil {
		return fmt.Errorf("agy settings: home directory: %w", herr)
	}
	path := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	disp := textbound.DisplayPath(path) // shareable errors: never the raw $HOME path
	// Serialize the read-modify-write (see trustlock.go): concurrent
	// launches otherwise lose each other's entry, last rename wins.
	lock, lerr := acquireTrustLock(path)
	if lerr != nil {
		return fmt.Errorf("agy settings %s: %w", disp, textbound.RedactFSErr(lerr))
	}
	defer lock.release()
	b, err := textbound.ReadCappedFile(path, maxAgySettingsBytes)
	if errors.Is(err, textbound.ErrFileTooLarge) {
		return fmt.Errorf("agy settings %s exceeds %d bytes; trim settings.json", disp, maxAgySettingsBytes)
	}
	if err != nil {
		return fmt.Errorf("agy settings %s: %w", disp, textbound.RedactFSErr(err))
	}
	// encoding/json replaces invalid UTF-8 bytes in strings with U+FFFD,
	// so re-marshalling an existing settings file would silently corrupt
	// unrelated values (and numbers via float64) that this launch does not
	// own. Keep the file's raw values as json.RawMessage and splice only
	// the trusted-workspace entry; a file that is not valid UTF-8 is
	// refused rather than rewritten lossily.
	if !utf8.Valid(b) {
		return fmt.Errorf("agy settings %s: not valid UTF-8", disp)
	}
	var settings map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&settings); err != nil {
		return fmt.Errorf("agy settings %s: %w", disp, textbound.RedactFSErr(err))
	}
	if settings == nil { // file holds JSON `null`: assignment below would panic
		settings = map[string]json.RawMessage{}
	}
	// A non-list trustedWorkspaces is corrupt user config, not an empty
	// list: appending via a nil list would silently discard every trust.
	// Unmarshalling the raw value validates its shape without disturbing
	// other raw values. One parse serves both checks below: elems keeps
	// each item's raw
	// bytes for the splice, and decoding each still-string element of the
	// same raw value is the validated shape (non-list is still refused);
	// parsing the value twice (once []any, once []RawMessage) doubled this
	// cost on every cold-process launch for no extra safety.
	var elems []json.RawMessage
	if raw, present := settings["trustedWorkspaces"]; present && !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &elems); err != nil {
			return fmt.Errorf("agy settings %s: trustedWorkspaces is not a list", disp)
		}
	}
	// JSON cannot store non-UTF-8 bytes: Marshal would turn a legal POSIX
	// path into U+FFFD and trust a directory that does not exist.
	if !utf8.ValidString(dir) {
		return fmt.Errorf("agy trusted workspace %s is not valid UTF-8; rename it to valid UTF-8", textbound.DisplayPath(dir))
	}
	cleanDir := norm.NFC.String(filepath.Clean(dir))
	for _, e := range elems {
		var s string
		if err := json.Unmarshal(e, &s); err == nil && norm.NFC.String(filepath.Clean(s)) == cleanDir {
			return nil
		}
	}
	if len(elems) >= maxTrustedWorkspaces {
		return fmt.Errorf("agy settings %s: trustedWorkspaces at cap %d; remove stale entries", disp, maxTrustedWorkspaces)
	}
	// Store the canonical form dedup compares on, not the raw caller string:
	// an NFD or trailing-slash entry need not byte-match the path agy opens.
	// Rebuild only this value: its existing items keep their raw bytes
	// (json.RawMessage elements round-trip verbatim), and cleanDir is
	// marshalled fresh. Other settings keys keep their exact raw bytes,
	// so big integers and float spellings survive untouched.
	enc, err := json.Marshal(cleanDir)
	if err != nil {
		return fmt.Errorf("agy settings %s: marshal: %w", disp, textbound.RedactFSErr(err))
	}
	elems = append(elems, enc)
	joined, err := json.Marshal(elems)
	if err != nil {
		return fmt.Errorf("agy settings %s: marshal: %w", disp, textbound.RedactFSErr(err))
	}
	// Compact per-item raw values, whitespace-normalized at the array level
	// only; item bytes themselves are verbatim.
	settings["trustedWorkspaces"] = joined
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("agy settings %s: marshal: %w", disp, textbound.RedactFSErr(err))
	}
	// Unique temp: a fixed suffix collides when two launches run concurrently (double-launch).
	// Under the trust lock, sweep temps stranded by a killed launch
	// (the deferred Remove below never ran); no live peer owns one now.
	textbound.PruneStaleTemps(filepath.Dir(path), ".settings-*", textbound.StaleTempMaxAge)
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("agy settings %s: temp: %w", disp, textbound.RedactFSErr(err))
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after the rename succeeds
	if _, err := f.Write(out); err != nil {
		cerr := f.Close()
		return fmt.Errorf("agy settings %s: write: %w", disp, errors.Join(textbound.RedactFSErr(err), textbound.RedactFSErr(cerr)))
	}
	if err := f.Chmod(0o600); err != nil {
		cerr := f.Close()
		return fmt.Errorf("agy settings %s: chmod: %w", disp, errors.Join(textbound.RedactFSErr(err), textbound.RedactFSErr(cerr)))
	}
	// Flush before the rename (plus the directory entry after) so a power
	// loss cannot roll the rename back to a truncated settings file.
	if err := f.Sync(); err != nil {
		cerr := f.Close()
		return fmt.Errorf("agy settings %s: sync: %w", disp, errors.Join(textbound.RedactFSErr(err), textbound.RedactFSErr(cerr)))
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("agy settings %s: close: %w", disp, textbound.RedactFSErr(err))
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("agy settings %s: rename: %w", disp, textbound.RedactFSErr(err))
	}
	if err := textbound.SyncDir(filepath.Dir(path)); err != nil {
		return fmt.Errorf("agy settings %s: sync dir: %w", disp, textbound.RedactFSErr(err))
	}
	return nil
}

// tmux runs the local tmux CLI, which has no other interface. ctx bounds the call; it also gets
// tmuxTimeout, so even a context with no deadline cannot hang status or ls on a stuck tmux.
func tmux(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, tmuxTimeout)
	defer cancel()
	// capture-pane is the only verbose output here (bounded by -S -200);
	// cap the rest at the same snippet bound so a runaway tmux cannot OOM.
	var out bytes.Buffer
	c := execctx.Command(ctx, "tmux", args...)
	c.WaitDelay = tmuxWaitDelay
	c.Stdout = textbound.NewBoundedWriter(&out, maxTmuxOutputBytes)
	if err := c.Run(); err != nil {
		if werr := c.Stdout.(*textbound.Writer).Err(); werr != nil {
			err = errors.Join(err, werr)
		}
		return nil, err
	}
	if w := c.Stdout.(*textbound.Writer); w.Err() != nil {
		return nil, w.Err()
	}
	return out.Bytes(), nil
}

// tmuxAbsent reports whether err is tmux's own "no such session" answer:
// has-session exits 1 for that, and only that. Any other failure (tmux
// missing, server down, timeout) is not absence — treating it as Stopped
// (Status) or as already-released (Release) would silently claim a live
// cloud agent is gone and leak it.
func tmuxAbsent(err error) bool {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return false
	}
	return ee.ExitCode() == 1
}

func (agy) Status(ctx context.Context, s *session.Session) Status {
	st, _ := (agy{}).StatusErr(ctx, s)
	return st
}

// StatusErr is Status with the cause on Unknown (tmux unreadable, log
// missing), so ls can name it instead of a bare "unknown".
func (agy) StatusErr(ctx context.Context, s *session.Session) (Status, error) {
	if _, err := tmux(ctx, "has-session", "-t", "="+tmuxName(s)); err != nil {
		if tmuxAbsent(err) {
			return Stopped, nil
		}
		return Unknown, fmt.Errorf("check tmux session %s: %w", tmuxName(s), err)
	}
	log, err := agyLogTail(s)
	switch {
	case err != nil:
		return Unknown, fmt.Errorf("read agy log for %s: %w", tmuxName(s), err)
	case bytes.Contains(log, []byte("RESOURCE_EXHAUSTED")):
		return Refused, nil // "Reached the limit of 15 running environments"
	case bytes.Contains(log, []byte("Failed to send message")):
		return Failed, nil
	}
	return Running, nil
}

// agyLogTail reads at most the last maxAgyLogBytes of s's agy log. A log
// shorter than the window reads whole; a longer one seeks to the window
// (clamped to a regular file the stat describes) so Status never buffers
// the whole CLI log. The fd closes on every path.
func agyLogTail(s *session.Session) ([]byte, error) {
	logPath, err := agyLog(s)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(logPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxAgyLogBytes {
		if !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("agy log is not a regular file")
		}
		if _, err := f.Seek(fi.Size()-maxAgyLogBytes, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.ReadAll(io.LimitReader(f, maxAgyLogBytes))
}

// Release closes the local CLI. That does not end the remote turn: the agent ends it when it sees the
// release file, which rm writes, or by itself when nobody connected (orphanAfter).
//
// The agy log is removed only after the tmux session is gone: it is the
// evidence Status classifies an agent as Refused/Failed from, so deleting
// it first would turn a failed release (broken tmux) into Status=Unknown
// with the refusal record gone, while the caller keeps the session for a
// retry that can no longer tell why the agent never started. A stale log
// left by a failed release is harmless: Status checks has-session first.
func (agy) Release(ctx context.Context, s *session.Session) error {
	if _, err := tmux(ctx, "has-session", "-t", "="+tmuxName(s)); err != nil {
		if !tmuxAbsent(err) {
			return fmt.Errorf("check tmux session %s before release: %w", tmuxName(s), err)
		}
	} else if _, err := tmux(ctx, "kill-session", "-t", "="+tmuxName(s)); err != nil {
		return err
	}
	logPath, err := agyLog(s)
	if err != nil {
		return err
	}
	if err := os.Remove(logPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
