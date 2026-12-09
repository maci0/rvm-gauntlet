package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/execctx"
	"github.com/maci0/rvm-gauntlet/internal/retry"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

const (
	// maxTrustedFoldersBytes caps trusted_folders.toml: grokToken already
	// caps auth.json at 1 MiB for the same reason — a runaway/corrupt file
	// here appends one section per workspace, unbounded, and trustGrokFolder
	// runs on every launch. Past the cap the repair/append path fails
	// instead of buffering the whole file.
	maxTrustedFoldersBytes = 1 << 20
	// grokWaitS is a ~58-minute sleep holding the VM between agent steps. Grok moves a foreground
	// command to the background after ~54 min; cloudPrompt tells the agent to re-run the release
	// check immediately when a sleep returns or times out, so the longer wait is safe.
	grokWaitS = 3500
	// cursorRPC is the Connect endpoint the grok CLI itself calls, authenticated with its own login.
	cursorRPC  = "https://api2.cursor.sh/aiserver.v1.BackgroundComposerService/"
	rpcTimeout = 30 * time.Second
	// grokLaunchTimeout bounds one `grok cloud send`; without it a hung CLI
	// pins the launch (and, via ctx, every later step) forever.
	grokLaunchTimeout = 2 * time.Minute
	// maxGrokOutputBytes caps `grok cloud send` capture: it prints one JSON
	// line, so anything larger is a runaway CLI, not data to keep.
	maxGrokOutputBytes = 1 << 20
)

type grok struct{}

func init() {
	Register("grok", func(map[string]string) (Backend, error) { return grok{}, nil })
}

func (grok) Cloud() bool { return true }

// Workdir: Grok checks the launch repo out at /workspace.
func (grok) Workdir() string { return "/workspace" }

func (g grok) Provision(ctx context.Context, s *session.Session, env Env) error {
	restore := func() {}
	err := provisionCloud(ctx, g, s, env, grokWaitS, func(ctx context.Context, s *session.Session, prompt string) error {
		if env.BootTailcat != nil && env.BootTailcat() {
			r, err := bootTailcat(ctx, s, env)
			if err != nil {
				if env.Log != nil {
					fmt.Fprintf(env.Log, "warning: tailcat will not start at boot, the agent starts it: %s\n", textbound.SingleLine(textbound.RedactHome(err.Error())))
				}
			} else {
				restore = r
			}
		}
		return g.launchAt(ctx, s, prompt, env.now())
	})
	// The VM has booted once the address is in, and a failed launch boots nothing more of ours.
	restore()
	if err != nil {
		return err
	}
	// After the address, so the provider has already titled the agent from its prompt and does not
	// overwrite this name. A failed rename costs only the label.
	if err := nameAgent(ctx, s); err != nil && env.Log != nil {
		fmt.Fprintf(env.Log, "warning: could not name agent %s: %s\n", s.Agent, textbound.SingleLine(textbound.RedactHome(err.Error())))
	}
	return nil
}

// nameAgent replaces the title Grok generates from the prompt ("Tailcat ssh server") with the run's
// repo, branch and session ID. RenameBackgroundComposer takes the new title in newName; an unknown
// field name is accepted and clears the title.
func nameAgent(ctx context.Context, s *session.Session) error {
	name := fmt.Sprintf("gauntlet %s@%s (%s)", s.Repo, s.Branch, s.ID)
	if s.NoGauntlet {
		name = fmt.Sprintf("VM %s@%s (%s)", s.Repo, s.Branch, s.ID)
	}
	return rpc(ctx, "RenameBackgroundComposer", map[string]string{
		"bcId": s.Agent, "newName": name,
	}, nil)
}

// launchAt starts through the grok CLI (the public create API needs a
// dashboard API key, and the CLI's create call also records the branch
// state it starts from), with the trust instant injected so a simulated
// run writes a reproducible trusted_folders.toml instead of the host
// wall clock.
func (grok) launchAt(ctx context.Context, s *session.Session, prompt string, now time.Time) error {
	// Idempotent rerun: a launch retry after an ambiguous failure (the
	// CLI created the agent but its reply was lost, or Provision is
	// re-entered with s already recorded) must adopt the recorded agent,
	// not spawn a second one. grok cloud send has no idempotency key and
	// counts against the plan limit, so a duplicate leaks a running VM.
	// Same guard shape as agy's tmux-name check and grok Release's
	// status-first reconcile.
	if s.Agent != "" {
		return nil
	}
	if _, err := exec.LookPath("grok"); err != nil {
		return fmt.Errorf("grok CLI not found: %w", err)
	}
	if err := trustGrokFolderAt(s.Dir, now); err != nil {
		return err
	}
	lctx, cancel := context.WithTimeout(ctx, grokLaunchTimeout)
	defer cancel()
	c := execctx.Command(lctx, "grok", "cloud", "send", "-m", prompt, "--format", "json")
	c.Dir = s.Dir
	var out, errb bytes.Buffer
	outW := textbound.NewBoundedWriter(&out, maxGrokOutputBytes)
	errW := textbound.NewBoundedWriter(&errb, textbound.ErrorSnippetBytes)
	c.Stdout, c.Stderr = outW, errW
	runErr := c.Run()
	if runErr == nil {
		runErr = outW.Err()
	}
	var res struct {
		BcID string `json:"bcId"`
	}
	// Parse the raw output, not Snippet: Snippet replaces CR/ESC with U+FFFD,
	// which glues onto a CRLF- or ANSI-wrapped final JSON line and fails the
	// parse (leaking the agent). LastLine strips the CR and ANSI sequences.
	// Record any agent the CLI created before reporting failure, so rollback's Release can archive
	// it instead of leaking a running cloud agent that counts against the plan limit.
	if last := textbound.LastLine(out.String()); last != "" {
		if uerr := json.Unmarshal([]byte(last), &res); uerr != nil && runErr == nil {
			return fmt.Errorf("grok cloud send: parse last output line as JSON: %w (output: %s)", uerr, textbound.RedactHome(textbound.SingleLine(out.String())))
		}
		if res.BcID != "" {
			s.Agent = res.BcID
		}
	}
	if runErr != nil || res.BcID == "" {
		// SingleLine (Snippet + newline collapse): this text lands in
		// the error the operator reads, and cloud-CLI output can carry
		// ANSI/CR/bidi spoofing. The plan-limit substring check below
		// runs on the same value — Snippet only drops controls/format,
		// so the ASCII needle survives.
		msg := textbound.RedactHome(textbound.SingleLine(errb.String() + "\n" + out.String()))
		if strings.Contains(msg, "reached the limit") {
			return fmt.Errorf("grok refused the agent: plan limit of running cloud agents reached (10 on Premium); stop one with rvm-gauntlet rm")
		}
		if runErr != nil {
			// BcID presence only decides whether rollback can archive
			// the agent (recorded above); the failure text is the same.
			return fmt.Errorf("grok cloud send failed: %w: %s", runErr, msg)
		}
		return fmt.Errorf("grok cloud send failed: no agent id in output: %s", msg)
	}
	return nil
}

// trustGrokFolder appends dir to grok's trusted folders; grok cloud send refuses untrusted folders.
func trustGrokFolder(dir string) error { return trustGrokFolderAt(dir, rpcNowTime()) }

// trustGrokFolderAt is trustGrokFolder with the decided_at instant injected, so a
// simulated run writes a reproducible trust file instead of the host wall clock.
func trustGrokFolderAt(dir string, now time.Time) error {
	home, herr := textbound.HomeDir()
	if herr != nil {
		return fmt.Errorf("grok trusted folders: home directory: %w", herr)
	}
	path := filepath.Join(home, ".grok", "trusted_folders.toml")
	disp := textbound.DisplayPath(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(err))
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(err))
	}
	// Serialize the read-check-append: concurrent launches racing here
	// both saw "absent" and appended duplicate sections (see trustlock.go).
	lock, lerr := acquireTrustLock(path)
	if lerr != nil {
		return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(lerr))
	}
	defer lock.release()
	b, err := textbound.ReadCappedFile(path, maxTrustedFoldersBytes)
	if errors.Is(err, textbound.ErrFileTooLarge) {
		return fmt.Errorf("grok trusted folders %s exceeds %d bytes; trim trusted_folders.toml", disp, maxTrustedFoldersBytes)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(err))
	}
	// Dedup on the NFC-normalized, cleaned key: the same directory can be
	// reported NFD (macOS) by git and NFC by config, and byte equality
	// would append a duplicate section per launch.
	cleanDir := norm.NFC.String(filepath.Clean(dir))
	// TOML %q cannot represent non-UTF-8 bytes: Go emits \xff, which is
	// not a valid TOML escape, so grok would never match the folder.
	if !utf8.ValidString(dir) {
		return fmt.Errorf("grok trusted folder %s is not valid UTF-8; rename it to valid UTF-8", textbound.DisplayPath(dir))
	}
	// Repair a torn append first: a crash mid-append can leave this
	// folder's header (or part of its two lines) at EOF. A header-alone
	// section reads present to trustedFolderPresent, so checking that
	// first would return success and strand the folder untrusted (and
	// the TOML invalid) forever. Drop the partial section for this dir
	// (up to the next header or EOF) and rewrite the file whole via a
	// temp+rename, so the rerun converges on one complete entry below.
	// A complete section is never dropped, so this is a no-op then.
	if fixed, torn := dropTornTrustSection(b, cleanDir); torn {
		// Under the trust lock: sweep repair temps stranded by a killed
		// repair (the deferred Remove below never ran) — no live peer
		// can own one while this lock is held.
		textbound.PruneStaleTempsAt(filepath.Dir(path), ".trusted-*", textbound.StaleTempMaxAge, now)
		tmp, terr := os.CreateTemp(filepath.Dir(path), ".trusted-*.tmp")
		if terr != nil {
			return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(terr))
		}
		tmpPath := tmp.Name()
		defer os.Remove(tmpPath)
		if _, werr := tmp.Write(fixed); werr != nil {
			cerr := tmp.Close()
			return fmt.Errorf("grok trusted folders %s: %w", disp, errors.Join(textbound.RedactFSErr(werr), textbound.RedactFSErr(cerr)))
		}
		if serr := tmp.Sync(); serr != nil {
			cerr := tmp.Close()
			return fmt.Errorf("grok trusted folders %s: %w", disp, errors.Join(textbound.RedactFSErr(serr), textbound.RedactFSErr(cerr)))
		}
		if cerr := tmp.Close(); cerr != nil {
			return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(cerr))
		}
		if rerr := os.Rename(tmpPath, path); rerr != nil {
			return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(rerr))
		}
		if err := textbound.SyncDir(filepath.Dir(path)); err != nil {
			return fmt.Errorf("grok trusted folders %s: sync dir: %w", disp, textbound.RedactFSErr(err))
		}
		b = fixed
	}
	if trustedFolderPresent(b, cleanDir) {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("grok trusted folders %s: %w", disp, textbound.RedactFSErr(err))
	}
	// decided_at is an epoch-seconds instant: UTC is inherent to Unix(), host zone and DST irrelevant.
	if _, err := fmt.Fprintf(f, "\n[folders.%s]\ntrusted = true\ndecided_at = %d\n", tomlQuote(cleanDir), now.UTC().Unix()); err != nil {
		cerr := f.Close()
		return fmt.Errorf("grok trusted folders %s: write: %w", disp, errors.Join(textbound.RedactFSErr(err), textbound.RedactFSErr(cerr)))
	}
	// Flush before success is reported: otherwise a crash right after a
	// "trusted" launch can lose the entry and the next launch re-trusts
	// (or fails) inconsistently. Directory sync confirms the create landed.
	if err := f.Sync(); err != nil {
		cerr := f.Close()
		return fmt.Errorf("grok trusted folders %s: sync: %w", disp, errors.Join(textbound.RedactFSErr(err), textbound.RedactFSErr(cerr)))
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("grok trusted folders %s: close: %w", disp, textbound.RedactFSErr(err))
	}
	if err := textbound.SyncDir(filepath.Dir(path)); err != nil {
		return fmt.Errorf("grok trusted folders %s: sync dir: %w", disp, textbound.RedactFSErr(err))
	}
	return nil
}

// tomlQuote renders s as a TOML basic string. Go's %q is close but not
// TOML: it emits \xHH and \v for controls TOML has no such escape for
// (a repo path with U+0001 or U+000B is legal on POSIX), and a TOML
// parser then rejects the whole trusted_folders.toml. Controls with a
// TOML escape (\t \n \f \r \" \\) keep it; everything else below U+0020
// and U+007F becomes \u00XX, the form TOML requires.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// dropTornTrustSection removes a trailing incomplete section for cleanDir:
// a header line naming the folder whose following lines do not yet form a
// complete entry (trusted = true and decided_at = <digits>) before the next
// header or EOF — the shape a crash mid-append leaves. It reports the
// rewritten bytes and whether anything was dropped. A complete section is
// never dropped (trustedFolderPresent already returned true for it), and
// sections for other folders are preserved verbatim.
func dropTornTrustSection(b []byte, cleanDir string) ([]byte, bool) {
	text := string(b)
	lines := strings.SplitAfter(text, "\n")
	start := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		const prefix = "[folders.\""
		if !strings.HasPrefix(trimmed, prefix) || !strings.HasSuffix(trimmed, "\"]") {
			continue
		}
		quoted := trimmed[len("[folders.") : len(trimmed)-1]
		if p, err := tomlUnquote(quoted); err == nil && norm.NFC.String(filepath.Clean(p)) == cleanDir {
			start = i
			break
		}
	}
	if start < 0 {
		return b, false
	}
	// Section body runs to the next header or EOF; complete means both
	// required lines present with sane values.
	end := len(lines)
	complete := true
	haveTrusted, haveDecided := false, false
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "[") {
			end = i
			break
		}
		switch {
		case trimmed == "trusted = true":
			haveTrusted = true
		case strings.HasPrefix(trimmed, "decided_at = "):
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "decided_at = "))
			if _, err := strconv.ParseInt(rest, 10, 64); err == nil {
				haveDecided = true
			}
		}
	}
	complete = haveTrusted && haveDecided
	if complete {
		return b, false
	}
	// Keep everything after lines[start:end] verbatim: the section need not
	// be trailing — a later append for another folder can sit behind a torn
	// one. Also drop the blank separator line before the header, so the
	// rewrite does not accumulate blanks.
	keep := sumLineLens(lines[:start])
	if start > 0 && strings.TrimSpace(lines[start-1]) == "" {
		keep -= len(lines[start-1])
	}
	out := append([]byte{}, b[:keep]...)
	out = append(out, b[sumLineLens(lines[:start])+sumLineLens(lines[start:end]):]...)
	return out, true
}

func sumLineLens(lines []string) int {
	n := 0
	for _, l := range lines {
		n += len(l)
	}
	return n
}

// trustedFolderPresent reports whether b already trusts cleanDir, comparing
// after NFC normalization so an NFD entry written by another tool matches
// an NFC query (and vice versa).
func trustedFolderPresent(b []byte, cleanDir string) bool {
	want := "[folders." + tomlQuote(cleanDir) + "]"
	if bytes.Contains(b, []byte(want)) {
		return true
	}
	// NFC is identity on already-NFC text (norm.String returns input
	// unchanged then), and the raw contains above already missed, so skip
	// the second contains scan in that common case.
	orig := string(b)
	text := norm.NFC.String(orig)
	if text != orig && strings.Contains(text, want) {
		return true
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		const prefix = "[folders.\""
		if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, "\"]") {
			continue
		}
		quoted := line[len("[folders.") : len(line)-1]
		if p, err := tomlUnquote(quoted); err == nil && norm.NFC.String(filepath.Clean(p)) == cleanDir {
			return true
		}
	}
	return false
}

// tomlUnquote decodes a quoted TOML basic string (strconv.Quote output is
// a subset: Go additionally accepts \xHH and \a \v, which an older file
// written with %q may carry — accepting them here keeps dedup working on
// those files; writing never emits them). TOML \uXXXX/\UXXXXXXXX escapes
// need translation first: Go's %q scanner reads \u literally stopping at
// the hex digits only by accident for some inputs ("/r/a<0x85>b" scanned
// fine above, but a trailing \u escape before the closing quote is
// truncated by Sscanf's %q verb rules), so expand them explicitly.
func tomlUnquote(quoted string) (string, error) {
	// Fast path: a plain Go double-quoted string with no \u escape.
	if !strings.Contains(quoted, `\u`) && !strings.Contains(quoted, `\U`) {
		return strconv.Unquote(quoted)
	}
	// Expand TOML \uXXXX / \UXXXXXXXX to the runes, then let strconv
	// handle the remaining Go escapes. Escaped backslashes are copied
	// through untouched so "\\u0041" stays literal backslash-u0041.
	var b strings.Builder
	b.Grow(len(quoted))
	for i := 0; i < len(quoted); {
		if quoted[i] == '\\' && i+1 < len(quoted) {
			switch quoted[i+1] {
			case '\\':
				b.WriteString(`\\`)
				i += 2
				continue
			case 'u', 'U':
				// Runes that cannot sit raw inside a Go quoted literal
				// (quote, backslash, newline) keep their escape form.
				// Surrogate halves (U+D800–U+DFFF) are not scalar values:
				// TOML forbids them, and WriteRune would emit U+FFFD,
				// silently collapsing a lone \ud800 onto a real U+FFFD
				// path and a valid pair "\ud83d\ude00" onto two U+FFFDs.
				// Reject them (and out-of-range/overflow values below)
				// so a corrupt escape fails the unquote instead.
				emit := func(v uint64) {
					switch rune(v) {
					case '"':
						b.WriteString(`\"`)
					case '\\':
						b.WriteString(`\\`)
					case '\n':
						b.WriteString(`\n`)
					default:
						b.WriteRune(rune(v))
					}
				}
				validScalar := func(v uint64) bool {
					return v <= 0x10ffff && (v < 0xd800 || v > 0xdfff)
				}
				if quoted[i+1] == 'u' && i+5 < len(quoted) {
					v, perr := strconv.ParseUint(quoted[i+2:i+6], 16, 32)
					if perr == nil && validScalar(v) {
						emit(v)
						i += 6
						continue
					}
					if perr == nil {
						// Parsed but not a scalar (surrogate): fail
						// closed rather than emitting U+FFFD.
						return "", strconv.ErrSyntax
					}
				}
				if quoted[i+1] == 'U' && i+9 < len(quoted) {
					if v, err := strconv.ParseUint(quoted[i+2:i+10], 16, 32); err == nil && validScalar(v) {
						emit(v)
						i += 10
						continue
					}
					if v, err := strconv.ParseUint(quoted[i+2:i+10], 16, 32); err == nil && !validScalar(v) {
						return "", strconv.ErrSyntax
					}
					// Overflow parses fail above (bitSize 32) and
					// fall through to strconv.Unquote, which errors.
				}
			}
		}
		b.WriteByte(quoted[i])
		i++
	}
	return strconv.Unquote(b.String())
}

func grokToken() (string, error) {
	home, herr := textbound.HomeDir()
	if herr != nil {
		return "", fmt.Errorf("grok login: home directory: %w", herr)
	}
	f, err := textbound.OpenNoFollowRegular(filepath.Join(home, ".grok", "auth.json"))
	if err != nil {
		return "", fmt.Errorf("grok login: %w", err)
	}
	defer f.Close()
	var auth map[string]struct {
		Key string `json:"key"`
	}
	// auth.json holds only the session entry; cap the decode at 1MiB so a
	// runaway/corrupt file cannot be buffered whole on every rpc call.
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&auth); err != nil {
		return "", fmt.Errorf("grok login in ~/.grok/auth.json: parse: %w", err)
	}
	if auth["cursor::session"].Key == "" {
		return "", errors.New("no grok login in ~/.grok/auth.json; run grok login")
	}
	return auth["cursor::session"].Key, nil
}

// rpcReadOnly marks the Connect methods that are safe to retry: reads may
// re-issue on transient failures, mutations (Archive*) get one attempt, like
// the GitHub client's non-safe methods — a retry after a lost response could
// re-issue a state change whose first outcome is unknown.
var rpcReadOnly = map[string]bool{
	"GetBackgroundComposerInfo":  true,
	"GetPersonalEnvironmentJson": true,
}

func rpcAttempts(method string) int {
	if rpcReadOnly[method] {
		return retry.Network.Attempts
	}
	return 1
}

// Test seams (mirroring github.apiBase): tests point the client at a local
// server and a fake login instead of ~/.grok/auth.json. rpcBackoffBase is
// the retry wait before the second attempt; a test proving the retry count
// shrinks it to milliseconds instead of burning Network's real 2s+ waits
// (attempt counts stay rpcAttempts-driven either way).
var (
	rpcToken    = grokToken
	rpcEndpoint = cursorRPC
	// rpcHTTPClient returns the process-wide Connect client: one Transport
	// for every rpc call, so keep-alive connections pool and retry attempts
	// reuse them. A fresh &http.Client{Timeout: rpcTimeout} per call (the
	// old default) builds a new Transport each time — its idle connections
	// linger unreachable until the idle timeout, one fresh TCP+TLS+HTTP/2
	// handshake per Status poll in ls, and the bodies that were read to EOF
	// cannot hand their connection to the next call. Tests replace the
	// whole pointer (srv.Client()).
	rpcHTTPClient  = &http.Client{Timeout: rpcTimeout, Transport: &http.Transport{MaxIdleConns: 4, MaxIdleConnsPerHost: 2, IdleConnTimeout: 90 * time.Second}}
	rpcBackoffBase = retry.Network.Base
	// rpcSleep waits between Connect retries; production leaves it nil
	// (retry's real timer). A simulator sets it — mirrored from
	// cli.App.Sleep at wiring — so retry backoff steps virtual time
	// instead of host time, like rpcNow for the Retry-After parse.
	rpcSleep func(ctx context.Context, d time.Duration) error
	// rpcNow supplies the wall clock for HTTP-date Retry-After parsing;
	// production leaves it nil (time.Now in rpcNowTime). A simulator/test
	// sets it so a date-form hint derives a reproducible wait, mirroring
	// github.Client.now. Status/Release carry no Env, so — like rpcToken —
	// this seam is package-level rather than threaded through Backend.
	rpcNow func() time.Time
)

// rpcMu guards rpcSleep/rpcNow: cli.dispatch rewires both per run while
// `ls`/`status` worker goroutines still read them through rpc — an
// unguarded write races those reads (same shape as vm.DialSleep). Writes
// go through SetRPCSleep/SetRPCNow, reads through rpcSleepFn/rpcNowTime;
// tests assign the vars directly before any concurrent reader exists.
var rpcMu sync.Mutex

// rpcNowTime is the rpc clock: the injected rpcNow, else the real wall clock.
func rpcNowTime() time.Time {
	rpcMu.Lock()
	now := rpcNow
	rpcMu.Unlock()
	if now != nil {
		return now()
	}
	return time.Now()
}

func rpcSleepFn() func(ctx context.Context, d time.Duration) error {
	rpcMu.Lock()
	defer rpcMu.Unlock()
	return rpcSleep
}

// SetRPCSleep mirrors cli.App.Sleep into rpcSleep; nil keeps retry's real
// timer. Status/Release carry no Env/App, so cli.dispatch does this once
// per run — the same package-level shape as rpcNow/rpcToken.
func SetRPCSleep(sleep func(ctx context.Context, d time.Duration) error) {
	rpcMu.Lock()
	rpcSleep = sleep
	rpcMu.Unlock()
}

// SetRPCNow mirrors cli.App.Now into rpcNow; nil keeps the real wall clock.
// Like SetRPCSleep, cli.dispatch does this once per run — the same
// package-level shape as SetRPCSleep/rpcToken — so grok's HTTP-date
// Retry-After waits and decided_at stamps derive from the App clock
// (a simulator's seeded instant) instead of the host wall clock.
// Status/Release carry no Env/App and rpc/Status/Release do not receive
// Env.Now explicitly (launchAt receives Env.Now explicitly instead).
func SetRPCNow(now func() time.Time) {
	rpcMu.Lock()
	rpcNow = now
	rpcMu.Unlock()
}

// RPCNowFn returns the current rpcNow seam under the same lock dispatch
// writes through SetRPCNow with — the read side of that pair, for callers
// (tests) outside the package, mirroring vm.DialSleepFn.
func RPCNowFn() func() time.Time {
	rpcMu.Lock()
	defer rpcMu.Unlock()
	return rpcNow
}

// rpcStatusError is a non-200 Connect response, mirroring github's
// statusError: callers and tests match the numeric Code (errors.As)
// instead of substring-matching the rendered status text, whose wording
// is the peer's, not ours.
type rpcStatusError struct {
	Method string
	Code   int
	Status string // e.g. "404 Not Found"
	Body   string // trimmed response body, already capped by the caller
	// Err is a body read/drain failure, when the snippet was cut short.
	Err error
}

func (e *rpcStatusError) Unwrap() error { return e.Err }

func (e *rpcStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s: %s: %s", e.Method, e.Status, e.Body)
	}
	return fmt.Sprintf("%s: %s", e.Method, e.Status)
}

// rpcClient is rpcHTTPClient with redirects held to the initial host:
// rpc carries the grok login token, and a redirect to another host (or
// an https->http downgrade on the same host) must not carry it off-host
// or in cleartext. Tests point rpcEndpoint at a loopback server, whose
// same-host hops still pass. The shared client is copied, never
// mutated; a test-set CheckRedirect on it still runs first. *blocked is
// set when a hop is rejected, so rpc fails permanently instead of
// retrying a refusal.
func rpcClient(blocked *atomic.Bool) *http.Client {
	base := rpcHTTPClient
	if base == nil {
		base = &http.Client{Timeout: rpcTimeout}
	}
	hc := *base
	prev := base.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if prev != nil {
			if err := prev(req, via); err != nil {
				return err
			}
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		first := via[0].URL
		if req.URL.Host != first.Host {
			blocked.Store(true)
			return fmt.Errorf("refusing RPC redirect to different host %q", req.URL.Host)
		}
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			blocked.Store(true)
			return fmt.Errorf("refusing RPC redirect downgrade to %q", req.URL.Scheme)
		}
		return nil
	}
	return &hc
}

// rpc invokes an undocumented but CLI-shipped Connect method with the CLI's own login.
func rpc(ctx context.Context, method string, body, out any) error {
	token, err := rpcToken()
	if err != nil {
		return err
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var blocked atomic.Bool
	hc := rpcClient(&blocked)
	// Snapshot the test seams once per call: a test reassigns them
	// (defer-restore) while retry attempts here still read them, and a
	// torn read could send an attempt at a stale endpoint or client.
	endpoint, base := rpcEndpoint, rpcBackoffBase
	policy := retry.Network
	policy.Base = base
	policy.Attempts = rpcAttempts(method)
	policy.Sleep = rpcSleepFn()
	return retry.Do(ctx, policy, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+method, bytes.NewReader(payload))
		if err != nil {
			return retry.Permanent(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		resp, err := hc.Do(req)
		if err != nil {
			if blocked.Load() {
				return retry.Permanent(err)
			}
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, rerr := textbound.StatusSnippet(resp.Body)
			err := &rpcStatusError{Method: method, Code: resp.StatusCode, Status: resp.Status, Body: body, Err: rerr}
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				return retry.After(err, retry.ParseRetryAfter(resp.Header, rpcNowTime()))
			}
			return retry.Permanent(err)
		}
		if out == nil {
			textbound.DrainBody(resp.Body) // unread body would close, not pool, this connection
			return nil
		}
		derr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
		textbound.DrainBody(resp.Body) // the capped decode stops early; drain the tail for reuse
		return derr
	})
}

func (grok) Status(ctx context.Context, s *session.Session) Status {
	st, _ := (grok{}).StatusErr(ctx, s)
	return st
}

// StatusErr is Status with the RPC cause on Unknown, so ls/status/Release
// can name why the provider could not be read (no login, 401, timeout)
// instead of a bare "unknown" that reads as provider silence.
func (grok) StatusErr(ctx context.Context, s *session.Session) (Status, error) {
	var info struct {
		Composer struct {
			Composer struct {
				Status     string `json:"status"`
				IsArchived bool   `json:"isArchived"`
			} `json:"composer"`
		} `json:"composer"`
	}
	if err := rpc(ctx, "GetBackgroundComposerInfo", map[string]string{"bcId": s.Agent}, &info); err != nil {
		return Unknown, err
	}
	c := info.Composer.Composer
	switch {
	case c.IsArchived:
		return Stopped, nil
	// QUEUED is a live agent the provider has not started yet: mapping it
	// Unknown would block Release forever (its default fails closed) and
	// strand a queued VM with no handle. PAUSED is the mirror: accepted
	// then suspended, its turn over, so Release archives without asking
	// the provider to resume it first.
	case strings.HasSuffix(c.Status, "_RUNNING"), strings.HasSuffix(c.Status, "_CREATING"),
		strings.HasSuffix(c.Status, "_QUEUED"):
		return Running, nil
	case strings.HasSuffix(c.Status, "_ERROR"):
		return Failed, nil
	case strings.HasSuffix(c.Status, "_FINISHED"):
		return Finished, nil
	case c.Status == "":
		return Unknown, fmt.Errorf("grok status for agent %s: provider returned no status", s.Agent)
	case strings.HasSuffix(c.Status, "_COMPLETED"), strings.HasSuffix(c.Status, "_CANCELLED"),
		strings.HasSuffix(c.Status, "_ARCHIVED"), strings.HasSuffix(c.Status, "_SUCCEEDED"),
		strings.HasSuffix(c.Status, "_PAUSED"):
		return Stopped, nil
	}
	// Unrecognized provider status (new enum value, renamed field): fail
	// closed as Unknown, never Stopped. Release treats Stopped as
	// already-released and skips Archive, so mapping an unknown live
	// state to Stopped would strand a running VM with no handle; ls
	// showing unknown for a new terminal state is the safe direction.
	return Unknown, fmt.Errorf("grok status for agent %s: unrecognized provider status %q", s.Agent, c.Status)
}

// holdFollowup is the message Resume sends; the agent still has the launch prompt, so it knows step 3.
const holdFollowup = "My run on this VM is still going. Go back to step 3 now: run its command again and keep this turn open until it prints RELEASE."

// Resume re-opens the turn of an agent that ended it early (Finished), so it holds the VM again;
// Grok recycles a finished agent's VM, run and all. resumed reports whether a follow-up was sent.
// Callers use it only while the run still goes: after the run, step 3 prints RELEASE at once.
//
// The status check and the follow-up POST are one read-modify-write across
// processes: wait and attach poll Resume on independent timers (and an
// operator can run status beside attach), so without serialization two
// callers both read Finished before either POST lands and the agent gets
// the same follow-up twice — a non-idempotent append the provider has no
// deduplication key for. The per-session trust lock (O_EXCL file, stale-break
// for a crashed holder) serializes check-and-send across processes; the
// waiter re-reads status inside the lock, so it sends nothing once the
// first caller's follow-up has flipped the agent to RUNNING. The lock file
// lives in the cache dir beside the per-session log, one per session,
// removed on release. A lost-response send (POST landed, reply dropped)
// reconciles: the RPC error path re-reads status once and, only on a
// proven non-Finished state, adopts the landed follow-up as this call's
// resume instead of erroring into a duplicate send on the next poll.
func (grok) Resume(ctx context.Context, s *session.Session) (resumed bool, err error) {
	if s.Agent == "" {
		return false, nil
	}
	// An unreadable status is a failure the caller warns on, not a silent
	// "not finished": folding a token/RPC error into (false, nil) hid a
	// dead-login resume loop behind silence (resumeAgent warns on err).
	if st, serr := (grok{}).StatusErr(ctx, s); serr != nil {
		return false, fmt.Errorf("check agent %s before resume: %w", s.Agent, serr)
	} else if st != Finished {
		return false, nil
	}
	lockPath, lerr := resumeLockPath(s)
	if lerr != nil {
		return false, lerr
	}
	lock, lerr := acquireTrustLock(lockPath)
	if lerr != nil {
		// Fail soft like the status check above: a lock that cannot be
		// taken (held past lockTimeout) must not error the caller's own
		// work — the next poll retries. (false, nil) claims no resume,
		// exactly like a non-Finished status.
		return false, nil
	}
	defer lock.release()
	// Re-check under the lock: the caller ahead of us may already have
	// sent this turn's follow-up. Propagate an unreadable recheck like
	// the first check above: folding it into (false, nil) via Status
	// hid a transient RPC failure behind a silent "not finished".
	if st, serr := (grok{}).StatusErr(ctx, s); serr != nil {
		return false, fmt.Errorf("recheck agent %s before resume: %w", s.Agent, serr)
	} else if st != Finished {
		return false, nil
	}
	if err := rpc(ctx, "AddAsyncFollowupBackgroundComposer", map[string]string{"bcId": s.Agent, "followup": holdFollowup}, nil); err != nil {
		// Lost-response reconcile: the POST may have landed server-side
		// before its reply was dropped. If a fresh status read proves the
		// agent left Finished, this call's follow-up already landed —
		// adopt it (resumed=true) instead of erroring, because the next
		// poll would re-read Finished (status flip lag) and send a second
		// identical follow-up the provider cannot dedup. Only a proven
		// non-Finished adopts; Finished or unreadable keeps the error.
		if st, serr := (grok{}).StatusErr(ctx, s); serr == nil && st != Finished {
			return true, nil
		}
		return false, fmt.Errorf("resume agent %s: %w", s.Agent, err)
	}
	return true, nil
}

// resumeLockPath names the per-session lock file Resume serializes on, in
// the cache dir that holds the per-session log (agyLog) — one of the few
// local paths a grok session has. s.ID is validated at session load and
// reaches the file name only through that validation.
func resumeLockPath(s *session.Session) (string, error) {
	logPath, err := agyLog(s)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(logPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("resume lock dir %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
	}
	return filepath.Join(dir, s.ID+".resume.lock"), nil
}

// Release archives the agent, which ends its run; Grok recycles the VM minutes later (sometimes 40+).
//
// Idempotent: rm/rollback retry Release after any failure, and Archive
// itself is never retried (rpcAttempts=1) because a lost-response archive
// may have landed server-side. So Release first reads status: an already
// stopped/archived agent needs no second archive, and a retry after a
// lost-response 503 adopts the archive that applied instead of issuing
// another. Only a proven live agent is archived: an unreadable status
// (Unknown — provider down, login missing/expired, ctx cancelled) fails
// closed instead of archiving blind and reporting success, because a
// caller that forgets the session on this error path would strand a
// maybe-live agent with no handle. The session survives the error, so
// rm can be retried once the provider answers.
func (grok) Release(ctx context.Context, s *session.Session) error {
	if s.Agent == "" {
		return nil
	}
	st, serr := (grok{}).StatusErr(ctx, s)
	switch st {
	case Stopped:
		return nil
	case Running, Finished, Failed, Refused:
		return rpc(ctx, "ArchiveBackgroundComposer", map[string]string{"bcId": s.Agent}, nil)
	default: // Unknown: no proven state; never archive blind.
		// Name the cause: a bare "unreadable" sent the operator to retry
		// blind instead of re-running grok login or awaiting the provider.
		if serr != nil {
			return fmt.Errorf("release agent %s: status unreadable (%w); session kept for retry", s.Agent, serr)
		}
		return fmt.Errorf("release agent %s: status unreadable or unrecognized (provider unreachable, login unavailable, or a new provider state); session kept for retry", s.Agent)
	}
}
