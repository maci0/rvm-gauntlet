// Package session stores rvm-gauntlet sessions as JSON files, one per remote run.
package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/execctx"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

type Session struct {
	ID          string    `json:"id"`
	Backend     string    `json:"backend"`
	Agent       string    `json:"agent,omitempty"`     // grok: background composer id; agy: local tmux session
	Transport   string    `json:"transport,omitempty"` // TransportTailcat or TransportSSH
	Addr        string    `json:"addr,omitempty"`      // tailcat address, or host:port for TransportSSH
	Topic       string    `json:"topic,omitempty"`     // cloud: ntfy topic awaiting Addr; cleared once Addr is recorded
	User        string    `json:"user,omitempty"`      // SSH user; empty means the local user name
	Branch      string    `json:"branch"`
	Base        string    `json:"base"`    // commit the run started from; pull bundles what came after it
	Repo        string    `json:"repo"`    // owner/name on GitHub
	Dir         string    `json:"dir"`     // local repo root
	Workdir     string    `json:"workdir"` // repo checkout on the VM
	Args        []string  `json:"args"`    // gauntlet flags as given
	Keep        bool      `json:"keep,omitempty"`
	DeployKeyID int64     `json:"deploy_key_id,omitempty"`
	Created     time.Time `json:"created"`
	// Versions at launch; empty in sessions from before they were recorded.
	RvmVersion        string `json:"rvm_version,omitempty"`
	GauntletVersion   string `json:"gauntlet_version,omitempty"`
	MicroagentVersion string `json:"microagent_version,omitempty"`
}

const (
	TransportTailcat = "tailcat"
	TransportSSH     = "ssh"
)

// RegExp patterns for persisted session fields. Session files are written by
// this tool but read back by later invocations that interpolate ID, Addr,
// User, Workdir and Base into remote shell commands, local paths and dial
// calls; a crafted file must not reach those sinks unchecked.
var tailcatAddrPattern = regexp.MustCompile(`^tc[A-Za-z0-9_-]{20,}$`)

// maxSessionFileBytes caps one session record Load buffers. save() writes
// a MarshalIndent of Session — args are the only unbounded field and are
// argv-sized in practice — so 1 MiB is generous headroom that still
// bounds List's per-file allocation against a planted oversized file.
const maxSessionFileBytes = 1 << 20

// hasVariationSelector reports whether s carries a variation selector
// (U+FE00-U+FE0F or U+E0100-U+E01EF): invisible in most renderers yet a
// distinct code point, so "bo" + U+FE0F is not the login "bo".
func hasVariationSelector(s string) bool {
	for _, r := range s {
		if (r >= 0xfe00 && r <= 0xfe0f) || (r >= 0xe0100 && r <= 0xe01ef) {
			return true
		}
	}
	return false
}

// hasLoneSurrogateEscape reports whether raw JSON bytes contain a \uXXXX
// escape in D800-DFFF not paired with a following low-surrogate escape.
// encoding/json decodes a lone surrogate to U+FFFD, silently corrupting
// the field; a valid pair decodes to its astral rune and is left alone.
func hasLoneSurrogateEscape(b []byte) bool {
	for i := 0; i+1 < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		if b[i+1] == '\\' {
			i++ // escaped backslash: following "ud800" is literal text
			continue
		}
		if b[i+1] != 'u' || i+5 >= len(b) {
			continue
		}
		v, err := strconv.ParseUint(string(b[i+2:i+6]), 16, 32)
		if err != nil || v < 0xd800 || v > 0xdfff {
			continue
		}
		if v >= 0xdc00 {
			return true // low surrogate with no preceding high
		}
		// High surrogate: valid only if immediately followed by \udc00-\udfff.
		j := i + 6
		if j+5 < len(b) && b[j] == '\\' && b[j+1] == 'u' {
			if w, err := strconv.ParseUint(string(b[j+2:j+6]), 16, 32); err == nil && w >= 0xdc00 && w <= 0xdfff {
				i = j + 5
				continue
			}
		}
		return true
	}
	return false
}

// hasDotDotComponent reports whether path contains a ".." component between '/'s
// (or at either end), without allocating strings.Split's slice on every validate()
// call (List validates every session file): a streaming scan for "/../", a leading
// "../" or trailing "/..", plus the whole-string "..".
func hasDotDotComponent(path string) bool {
	if path == ".." {
		return true
	}
	if strings.HasPrefix(path, "../") || strings.HasSuffix(path, "/..") {
		return true
	}
	for i := 0; i+3 < len(path); i++ {
		if path[i] == '/' && path[i+1] == '.' && path[i+2] == '.' && path[i+3] == '/' {
			return true
		}
	}
	return false
}

func isHex(s string) bool {
	// 7..64: short forms (7+) are what git itself prints for abbreviated ids;
	// legacy files in the wild carry them, so they must stay loadable.
	return len(s) >= 7 && len(s) <= 64 && textbound.IsHex(s)
}

// validate checks every field a later command acts on. Empty fields stay
// allowed so minimal/legacy session files still load; a present field must
// be well-formed.
func (s *Session) validate() error {
	if !ValidID(s.ID) {
		return fmt.Errorf("bad session id")
	}
	if !KnownBackend(s.Backend) {
		return fmt.Errorf("unknown backend")
	}
	// DeployKeyID is 0 when absent and a positive GitHub id when present;
	// every reader tests != 0, so a negative id would read as present
	// (ls KEY=yes, rm demands a token) and name a key that cannot exist.
	if s.DeployKeyID < 0 {
		return fmt.Errorf("bad deploy key id")
	}
	switch s.Transport {
	case "", TransportTailcat, TransportSSH:
	default:
		return fmt.Errorf("unknown transport")
	}
	if !validTransportForBackend(s.Backend, s.Transport, s.Addr) {
		return fmt.Errorf("transport does not match backend for addr")
	}
	for _, f := range []struct{ name, val string }{
		{"addr", s.Addr}, {"topic", s.Topic}, {"user", s.User}, {"agent", s.Agent}, {"branch", s.Branch},
		{"base", s.Base}, {"repo", s.Repo}, {"dir", s.Dir}, {"workdir", s.Workdir},
	} {
		if textbound.HasControl(f.val) {
			return fmt.Errorf("%s contains control characters", f.name)
		}
	}
	if slices.ContainsFunc(s.Args, textbound.HasControl) {
		return errors.New("args contain control characters")
	}
	for _, v := range []string{s.RvmVersion, s.GauntletVersion, s.MicroagentVersion} {
		if !validVersion(v) {
			return errors.New("bad version")
		}
	}
	if s.Base != "" && !isHex(s.Base) {
		return fmt.Errorf("bad base commit")
	}
	// Topic is the ntfy secret the cloud prompt carries; a present value must
	// have NewTopicFrom's shape or a crafted file routs the address wait (and
	// the prompt splice) at an attacker-chosen topic. Shape-only: the secret
	// itself is never judged here. A topic beside a recorded Addr is stale
	// (cleared when Addr lands) and ignored by provisionCloud's rerun guard.
	if s.Topic != "" && !validTopic(s.Topic) {
		return fmt.Errorf("bad topic")
	}
	if s.Repo != "" {
		owner, name, ok := strings.Cut(s.Repo, "/")
		if !ok || owner == "" || name == "" || strings.Contains(name, "/") ||
			owner == "." || owner == ".." || name == "." || name == ".." {
			return fmt.Errorf("bad repo")
		}
		for _, r := range s.Repo {
			if r != '/' && !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '_' || r == '-') {
				return fmt.Errorf("bad repo")
			}
		}
	}
	// Mirror gitrepo.ValidBranch's shapes (session cannot import gitrepo
	// without pulling exec into this low layer): a crafted session file
	// must not smuggle a branch git refuses — leading '-', '/', trailing
	// '/', '.', ".lock", "//", "@{" or lone "@" — past this gate into the
	// remote clone/checkout argv (remote.Vars Branch -> setup.sh). Valid
	// Unicode branches (NBSP-led, combining marks) stay accepted, as
	// ValidBranch accepts them. The ASCII space in ContainsAny is the
	// one git bans; NBSP-led names pass both gates alike.
	if s.Branch != "" && (strings.HasPrefix(s.Branch, "-") || strings.HasPrefix(s.Branch, "/") ||
		strings.HasSuffix(s.Branch, "/") || strings.HasSuffix(s.Branch, ".") ||
		strings.HasSuffix(s.Branch, ".lock") ||
		strings.Contains(s.Branch, "..") || strings.Contains(s.Branch, "//") ||
		strings.Contains(s.Branch, "@{") || s.Branch == "@" ||
		strings.ContainsAny(s.Branch, " ~^:?*[") || strings.Contains(s.Branch, "\\")) {
		return fmt.Errorf("bad branch")
	}
	// A repo path may legally start with a space (see gitrepo.Git), which IsAbs
	// would call relative; judge absoluteness past any leading spaces.
	// Unicode spaces too (NBSP/U+3000 padding from a pasted config):
	// TrimLeft(" ") accepted the ASCII spelling while rejecting the
	// NBSP one, though both are padding before the same slash.
	if s.Dir != "" && !filepath.IsAbs(strings.TrimLeftFunc(s.Dir, unicode.IsSpace)) {
		return fmt.Errorf("dir is not absolute")
	}
	if s.Workdir != "" {
		if s.Workdir != "~" && !strings.HasPrefix(s.Workdir, "~/") && !strings.HasPrefix(s.Workdir, "/") {
			return fmt.Errorf("bad workdir")
		}
		if hasDotDotComponent(s.Workdir) {
			return fmt.Errorf("workdir contains ..")
		}
		// Workdir is the path setup.sh rm -rf's before publishing a fresh
		// clone, so a crafted session file naming "/", "~" or a broad
		// absolute path must not load: pin it to the exact shapes
		// backend.Workdir provisions (grok: /workspace; agy/ssh:
		// ~/.rvm/<id>/<repo-name>). Empty stays loadable for minimal
		// legacy files that never reach setup.
		want := ""
		switch s.Backend {
		case "grok":
			want = "/workspace"
		case "agy", sshBackend:
			if s.Repo != "" {
				_, name, _ := strings.Cut(s.Repo, "/")
				want = "~/.rvm/" + s.ID + "/" + name
			}
		}
		if want == "" || s.Workdir != want {
			return fmt.Errorf("bad workdir")
		}
	}
	for _, f := range []struct{ name, val string }{{"user", s.User}, {"agent", s.Agent}} {
		// Variation selectors (U+FE0F in "bo️", U+FE00–U+FE0F/U+E0100–U+E01EF
		// generally) are allowed in branches/dirs (legit emoji VS15/VS16)
		// but not in a login user or agent name: textbound.HasControl lets them
		// through for emoji branches, yet backend.parseHost refuses a
		// VS-bearing user, so a persisted "bo️" would load here and fail
		// cryptically at dial time. Reject at ingestion, matching
		// parseHost's user rule.
		if strings.HasPrefix(f.val, "-") || strings.ContainsAny(f.val, " /@;") || strings.IndexFunc(f.val, unicode.IsSpace) >= 0 || hasVariationSelector(f.val) {
			return fmt.Errorf("bad %s", f.name)
		}
	}
	switch s.Transport {
	case TransportSSH:
		if s.Addr != "" {
			host, port, err := net.SplitHostPort(s.Addr)
			n, perr := strconv.Atoi(port)
			if err != nil || host == "" || perr != nil || n < 1 || n > 65535 {
				return fmt.Errorf("bad addr")
			}
			// Addr must be in the canonical form parseHost stores —
			// lowercase/punycode host, canonical port — or the file
			// loads but dials/validates a different host than
			// known_hosts recorded. Re-joining must round-trip.
			if canon := canonicalSSHAddr(host, n); canon == "" || canon != s.Addr {
				return fmt.Errorf("bad addr")
			}
		}
	case TransportTailcat:
		if s.Addr != "" && !tailcatAddrPattern.MatchString(s.Addr) {
			return fmt.Errorf("bad addr")
		}
	}
	return nil
}

// validTopic reports whether topic has the shape ntfy.NewTopicFrom produces:
// "rvm-" plus 32 lowercase hex chars (16 random bytes). session cannot import
// ntfy (ntfy does not import session today, but session is the lower layer),
// so the shape is restated here; keep the two in step.
func validTopic(topic string) bool {
	if len(topic) != 36 || !strings.HasPrefix(topic, "rvm-") {
		return false
	}
	for _, r := range topic[4:] {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f') {
			return false
		}
	}
	return true
}

// canonicalSSHAddr returns host:port as parseHost stores it, or "" if host
// is not in that form: IP literals via net.IP.String, ASCII hosts already
// lowercase with no empty labels or leading dot, non-ASCII only as their
// punycode A-label (so raw Unicode never reaches known_hosts byte equality).
func canonicalSSHAddr(host string, port int) string {
	if ip := net.ParseIP(host); ip != nil {
		return net.JoinHostPort(ip.String(), strconv.Itoa(port))
	}
	if !utf8.ValidString(host) || host != strings.ToLower(host) || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") || host == "" || strings.HasPrefix(host, "-") {
		return ""
	}
	for _, r := range host {
		if r >= 0x80 {
			return ""
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// NewID names a session by its start time in UTC, which also sorts sessions by age.
// UTC (not local time) keeps the ID unique and ordered across DST transitions: in a fall-back
// repeated hour two distinct instants share one local wall time, and a year-less local ID
// collides a year apart and sorts after the next January. The full year preserves that order
// indefinitely; no stored local offset can freeze a DST-dependent value.
func NewID(t time.Time) string { return t.UTC().Format("20060102-150405") }

// storeDirErr renders a store-directory failure for shareable output:
// home-collapsed dir, redacted cause; a missing dir collapses to
// "no such file" (List treats it as empty, so only a racing removal
// or a blocked parent reaches here).
func storeDirErr(dir string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session store %s: no such file", textbound.DisplayPath(dir))
	}
	return fmt.Errorf("session store %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
}

// ValidID reports whether id has the form NewID produces or the legacy
// MMDD-HHMMSS form still found in stored sessions. IDs become file names
// and remote path fragments, so a traversal id (../evil, a/b) must never
// reach the filesystem; Remove of a missing well-formed id stays fine.
// validate, checkID and the store entry points all use it, so a file that
// saves can always load back. The field ranges are the calendar's, not a
// digit shape: time.Parse rejects impossible dates (2026-02-31, Feb 29 in a
// non-leap year, month 13, hour 24) that a shape-only check waved through as
// launch instants. The legacy layout is year-less, so Feb 29 stays valid
// there (year 0 is a leap year in the parse).
func ValidID(id string) bool {
	layout := "20060102-150405" // NewID
	switch len(id) {
	case 11: // legacy MMDD-HHMMSS, still found in stored sessions and tests
		layout = "0102-150405"
	case 15: // NewID YYYYMMDD-HHMMSS
	default:
		return false
	}
	_, err := time.Parse(layout, id)
	return err == nil
}

type Store struct{ Dir string }

// DefaultStore is $XDG_STATE_HOME/rvm-gauntlet, else ~/.local/state/rvm-gauntlet. Per the XDG
// spec a relative XDG_STATE_HOME does not name a state dir; DefaultStore
// keeps the home fallback (so a test constructing a Store directly never
// inherits a poisoned env), but the CLI must surface the misconfiguration
// via StateDirErr instead of silently using a different store than the
// operator configured — the same fail-fast cacheDir applies to
// XDG_CACHE_HOME.
// With no home directory at all (HOME unset and no passwd entry) the fallback would be a
// cwd-relative ".local/state/..." — the same silent cwd dependence the XDG rule exists to
// prevent — so use the system temp dir, where the store at least stays put across cwd changes.
func DefaultStore() Store {
	if d := strings.Trim(os.Getenv("XDG_STATE_HOME"), " \t\r\n"); filepath.IsAbs(d) {
		return Store{filepath.Join(d, "rvm-gauntlet")}
	}
	home, err := textbound.HomeDir()
	if err != nil {
		return Store{filepath.Join(os.TempDir(), "rvm-gauntlet-state")}
	}
	return Store{filepath.Join(home, ".local", "state", "rvm-gauntlet")}
}

// StateDirErr reports a set-but-relative XDG_STATE_HOME: the value names
// no state dir, so sessions would silently land in the home fallback
// while the operator believes they configured a custom location (and
// `ls`/`rm` then operate on the wrong store). Blank counts as unset.
// It also reports a missing home with no absolute XDG_STATE_HOME: the
// TempDir fallback in DefaultStore would otherwise let a launch succeed
// into a store a later command (HOME restored) reports as "no sessions"
// — the same fail-fast cacheDir applies when neither XDG_CACHE_HOME nor
// HOME is defined.
func StateDirErr() error {
	d := strings.Trim(os.Getenv("XDG_STATE_HOME"), " \t\r\n")
	if d != "" && !filepath.IsAbs(d) {
		return fmt.Errorf("path in $XDG_STATE_HOME is relative (set an absolute path or unset it)")
	}
	if d == "" {
		if _, err := textbound.HomeDir(); err != nil {
			return fmt.Errorf("no home directory and no absolute $XDG_STATE_HOME (set HOME or XDG_STATE_HOME)")
		}
	}
	return nil
}

// KnownBackend reports whether name is a backend this build can load sessions for.
// session is a lower layer than backend (backend imports session), so the list lives
// here and backend's registry can be built only from these names: backend.Register
// panics on any other name, which keeps the session file contract and the registry
// in one place. Private slice, so no caller can append a name (or mutate one in
// place) and desync the two checks.
func KnownBackend(name string) bool {
	return slices.Contains(knownBackends, name)
}

var knownBackends = []string{"agy", "grok", "ssh"}

// sshBackend is the one non-cloud backend; every other known backend is a
// cloud agent reaching its VM over tailcat. The Backend↔Transport pairing is
// a model invariant: Provision is the only writer and always sets the pair
// (ssh.go TransportSSH, cloud.go TransportTailcat), and every reader keys
// off one half or the other (vm dials by Transport, cli/backendFor by
// Transport, doctor/prepare by Cloud()). A file contradicting the pair
// loads in session but dials/authenticates as a different machine kind than
// its backend lifecycle assumes, so validate rejects it rather than
// letting two sources of truth drift. Empty Transport stays loadable only
// with no Addr (legacy minimal files): there is nothing to dial yet.
const sshBackend = "ssh"

// validTransportForBackend reports whether transport is the transport
// backend provisions. Empty is accepted only when addr is empty (see above).
func validTransportForBackend(backend, transport, addr string) bool {
	if transport == "" {
		return addr == ""
	}
	if backend == sshBackend {
		return transport == TransportSSH
	}
	return transport == TransportTailcat
}

func (st Store) path(id string) string { return filepath.Join(st.Dir, id+".json") }

// missingDirs lists the chain at or above dir that does not exist yet,
// deepest first. save() snapshots it before MkdirAll so the first-ever
// save can fsync every directory it creates, not just the store dir:
// syncing the store dir alone durably records the file's entry inside
// it, but a power loss can still roll back the store dir's own entry in
// its parent (and the grandparent's, for a nested XDG_STATE_HOME) —
// acked session, whole store gone, machine and deploy key leaked with
// no handle left. That is the first-launch window docs/recovery.md's
// "RPO, local state: zero" claim must not exempt.
func missingDirs(dir string) []string {
	var missing []string
	for d := filepath.Clean(dir); ; {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append(missing, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return missing
}

func syncDir(dir string) error {
	if err := textbound.SyncDir(dir); err != nil {
		return fmt.Errorf("session store %s: sync dir: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
	}
	return nil
}

// validUTF8 reports whether s is valid UTF-8. Session fields holding paths are stored as
// JSON strings, which cannot represent arbitrary bytes: encoding/json replaces invalid
// bytes with U+FFFD on marshal and unmarshal, silently corrupting a repo path with
// non-UTF-8 bytes (legal on POSIX). Reject such values instead of saving them lossily.
func validUTF8(field, v string) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("session %s is not valid UTF-8: JSON cannot store non-UTF-8 bytes without corruption; rename the path to valid UTF-8", field)
	}
	return nil
}

// ErrExists reports a session file already present; SaveNew fails rather than clobbering it.
var ErrExists = errors.New("session already exists")

// checkID is the one ID gate every store entry point applies, so Save/SaveNew/Load/
// Remove/Exists cannot drift apart on what counts as a session ID.
func checkID(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("invalid session id")
	}
	return nil
}

// normalizeCreated folds a persisted instant to UTC wall time with no monotonic
// reading, so the file content and later comparisons do not depend on the host
// zone, a DST offset frozen at write time, or the writing process's monotonic
// clock. Zero stays zero: legacy/minimal files may carry no instant, and
// callers (ls age) treat it as unknown rather than year 1.
func normalizeCreated(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC().Round(0)
}

func (s *Session) validUTF8Fields() error {
	for _, f := range []struct{ name, v string }{
		{"id", s.ID}, {"backend", s.Backend}, {"agent", s.Agent}, {"transport", s.Transport},
		{"addr", s.Addr}, {"topic", s.Topic}, {"user", s.User}, {"branch", s.Branch}, {"base", s.Base},
		{"repo", s.Repo}, {"dir", s.Dir}, {"workdir", s.Workdir},
	} {
		if err := validUTF8(f.name, f.v); err != nil {
			return err
		}
	}
	for i, a := range s.Args {
		if err := validUTF8("args", a); err != nil {
			return fmt.Errorf("%w (args[%d])", err, i)
		}
	}
	return nil
}

// save writes s to a unique temp in the store dir and invokes publish(tmpName) to install it.
func (st Store) save(s *Session, publish func(tmp string) error) error {
	s.Created = normalizeCreated(s.Created)
	if err := checkID(s.ID); err != nil {
		return err
	}
	if err := s.validate(); err != nil {
		return err
	}
	if err := s.validUTF8Fields(); err != nil {
		return err
	}
	// Snapshot the not-yet-existing chain before MkdirAll: after the
	// create, which levels are new (and each needs its entry fsynced in
	// its parent) is unknowable. A save that created the store dir
	// chain must sync it before acking, or the first session can vanish
	// whole on power loss despite the file+dir fsyncs below (see
	// missingDirs).
	created := missingDirs(st.Dir)
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return storeDirErr(st.Dir, err)
	}
	// MkdirAll does not tighten a pre-existing wider state dir; do.
	if err := os.Chmod(st.Dir, 0o700); err != nil {
		return storeDirErr(st.Dir, err)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("session %s: marshal: %w", s.ID, err)
	}
	// Load refuses a record over maxSessionFileBytes as corrupt; the
	// writer must refuse it too, or a launch with oversized Args (the
	// only unbounded field) acks a session no later command can load.
	if len(b) > maxSessionFileBytes {
		return fmt.Errorf("session %s exceeds %d bytes; shorten args", s.ID, maxSessionFileBytes)
	}
	// Sweep this ID's temps stranded by a killed save (the deferred
	// Remove below never ran); one such temp per crash would otherwise
	// sit in the store forever, invisible to List (it reads .json only).
	textbound.PruneStaleTemps(st.Dir, s.ID+".*.tmp", textbound.StaleTempMaxAge)
	tmp, err := os.CreateTemp(st.Dir, s.ID+".*.tmp")
	if err != nil {
		return fmt.Errorf("session %s temp in %s: %w", s.ID, textbound.DisplayPath(st.Dir), textbound.RedactFSErr(err))
	}
	defer os.Remove(tmp.Name()) // no-op after a successful publish
	if _, err := tmp.Write(b); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("session %s write: %w", s.ID, errors.Join(err, cerr))
	}
	if err := tmp.Chmod(0o600); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("session %s chmod: %w", s.ID, errors.Join(err, cerr))
	}
	// Flush before publishing: an acknowledged session that a power loss
	// rolls back to empty would be "corrupt", stranding its machine and
	// deploy key (see syncDir). The temp name is unique, so a failed sync
	// leaves the previous session file untouched.
	if err := tmp.Sync(); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("session %s sync: %w", s.ID, errors.Join(err, cerr))
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("session %s close: %w", s.ID, err)
	}
	if err := publish(tmp.Name()); err != nil {
		return fmt.Errorf("session %s publish: %w", s.ID, textbound.RedactFSErr(err))
	}
	if err := syncDir(st.Dir); err != nil {
		return fmt.Errorf("session %s: %w", s.ID, err)
	}
	// First save in a fresh store: also fsync each newly created
	// ancestor, deepest first, so the store dir's own entry is durable
	// in its parent too — otherwise the acked session can still roll
	// back to "no store dir at all" (see missingDirs). syncDir(st.Dir)
	// above already made the file entry durable inside the store.
	for _, d := range created {
		if err := syncDir(filepath.Dir(d)); err != nil {
			return fmt.Errorf("session %s: %w", s.ID, err)
		}
	}
	return nil
}

// Save writes s atomically, so a crash never leaves a half-written session behind.
func (st Store) Save(s *Session) error {
	return st.save(s, func(tmp string) error { return os.Rename(tmp, st.path(s.ID)) })
}

// SaveNew is Save that fails with ErrExists instead of overwriting an existing file. It closes
// the Exists-then-create TOCTOU between concurrent processes starting a session in the same second:
// the link is atomic, so exactly one racer installs its file. Two launches in the same second
// compute the same ID; Exists+Save would let both proceed and overwrite each other's session
// file, leaking one machine. Later saves for a claimed session use Save (overwrite).
func (st Store) SaveNew(s *Session) error {
	return st.save(s, func(tmp string) error {
		if err := os.Link(tmp, st.path(s.ID)); err != nil {
			if errors.Is(err, os.ErrExist) {
				return ErrExists
			}
			return err
		}
		return nil
	})
}

// Remove deletes the session file; a missing file is not an error.
func (st Store) Remove(id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	if err := os.Remove(st.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session %s remove: %w", id, textbound.RedactFSErr(err))
	} else if err == nil {
		// A removed file's entry must be durable; a missing file (or a
		// store dir that never existed) removed nothing, so its sync
		// failure is not an error.
		if err := syncDir(st.Dir); err != nil {
			return fmt.Errorf("session %s: %w", id, err)
		}
		return nil
	}
	// Missing file in an existing store: nothing was removed, so
	// nothing needs syncing; a never-created store dir likewise
	// has no entry to make durable (and must not be created here).
	return nil
}

// Exists reports whether a session with this id is stored.
func (st Store) Exists(id string) bool {
	if checkID(id) != nil {
		return false
	}
	_, err := os.Stat(st.path(id))
	return err == nil
}

// Load reads one session. Unknown keys, a filename/id mismatch, an unknown
// backend or transport, and any field Session.validate rejects are corrupt:
// silently accepting them would act on a run this build does not understand.
// The JSON schema is the compatibility contract across versions: new keys
// are additive (added with omitempty), existing keys are never renamed or
// removed, so a file
// written by an older release still loads (covered by the legacy-file test
// in legacy_test.go); the reverse is false — an older binary rejects a
// newer file's unknown keys as corrupt, so rollback must not strand
// sessions written by the newer release (see docs/recovery.md). validate allows empty fields for legacy/minimal
// files, but a present Base must be a full hex commit and a present Dir
// absolute — both hold for every file prepare() writes (rev-parse HEAD and
// --show-toplevel).
func (st Store) Load(id string) (*Session, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	// openSessionFile is the ownership chokepoint (see fileguard_*.go):
	// a session file must be this user's regular file, no wider than
	// the 0600 save() writes, and no symlink — otherwise a second
	// local user, or a planted link, hands this CLI a shape-valid
	// record steering dial/workdir/deploy-key deletion. List/Resolve/
	// Load all funnel here, so ls/attach/logs/ssh/status/wait/pull/rm
	// inherit the refusal (List names it like any corrupt file).
	sf, err := openSessionFile(st.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no session %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("session %s is corrupt: %w", id, textbound.RedactFSErr(err))
	}
	// Bounded read, like every other unbounded-file read in this tree:
	// Load runs per file in List, so a planted oversized session file
	// must not buffer whole. The cap is generous over a MarshalIndent
	// record (a few KiB); over it the file is corrupt, matching the
	// refusal shape of the checks below. Sizing via the open handle
	// (fstat) rather than a stat-then-read path keeps the guard's claim
	// that no swap after the check can change what is read.
	fi, serr := sf.Stat()
	if serr != nil {
		sf.Close()
		return nil, fmt.Errorf("session %s is corrupt: %w", id, textbound.RedactFSErr(serr))
	}
	if fi.Size() > maxSessionFileBytes {
		sf.Close()
		return nil, fmt.Errorf("session %s is corrupt: file exceeds %d bytes", id, maxSessionFileBytes)
	}
	b, err := io.ReadAll(io.LimitReader(sf, maxSessionFileBytes+1))
	cerr := sf.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("session %s: %w", id, textbound.RedactFSErr(err))
	}
	if int64(len(b)) > maxSessionFileBytes {
		return nil, fmt.Errorf("session %s is corrupt: file exceeds %d bytes", id, maxSessionFileBytes)
	}
	// encoding/json silently replaces invalid UTF-8 bytes with U+FFFD on
	// unmarshal: a file whose path bytes are not valid UTF-8 would load
	// with a mangled dir/branch instead of being rejected as corrupt
	// (the write side already refuses non-UTF-8 values; see validUTF8).
	if !utf8.Valid(b) {
		return nil, fmt.Errorf("session %s is corrupt: file is not valid UTF-8", id)
	}
	// Same lossy decode for lone-surrogate escapes: json turns \ud800
	// into U+FFFD, so the stored field would act on mangled text.
	if hasLoneSurrogateEscape(b) {
		return nil, fmt.Errorf("session %s is corrupt: lone surrogate escape", id)
	}
	var s Session
	// Decode the []byte directly: string(b) copied the whole file per
	// Load, and List Loads every session in the store.
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("session %s is corrupt: %w", id, err)
	}
	if s.ID != id {
		return nil, fmt.Errorf("session %s is corrupt: stored id does not match", id)
	}
	// Exactly one JSON value per file: trailing data after the object is corrupt, not ignored.
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("trailing data after session object")
		}
		return nil, fmt.Errorf("session %s is corrupt: %w", id, err)
	}
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("session %s is corrupt: %w", id, err)
	}
	// Fold any offset a legacy local-time file carries to the same UTC instant
	// new runs write, so List/Age never depend on a frozen DST offset.
	s.Created = normalizeCreated(s.Created)
	return &s, nil
}

// List returns all sessions, newest first. A corrupt file is skipped and
// named in the returned error (joined with any others): it must not block
// recovery of every other session — ls/Resolve/rm --all stay usable, and
// deleting an explicit corrupt ID still goes through Load's strict path.
// The caller decides whether a named-corrupt store is fatal (rm --all
// refuses to act blind); List itself only fails on store-level errors
// (unreadable directory). See docs/recovery.md "Corrupt session file".
func (st Store) List() ([]*Session, error) {
	ents, err := os.ReadDir(st.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, storeDirErr(st.Dir, err)
	}
	var out []*Session
	var corrupt []error
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		s, err := st.Load(id)
		if err != nil {
			corrupt = append(corrupt, err)
			continue
		}
		out = append(out, s)
	}
	// Created is an absolute instant (UTC when written by new runs); After compares instants
	// regardless of the zone inside each value, so old local-offset values still order correctly.
	// Equal Created (same-second launches, legacy files) tie-break on ID: ReadDir order is
	// filesystem-dependent, so without it Resolve/ls could pick different sessions per run.
	slices.SortFunc(out, func(a, b *Session) int {
		if a.Created.Equal(b.Created) {
			return strings.Compare(a.ID, b.ID)
		}
		if a.Created.After(b.Created) {
			return -1
		}
		return 1
	})
	return out, errors.Join(corrupt...)
}

// Resolve returns the session named id. Without an id it returns the newest session whose local repo is
// repoDir; outside a repo (repoDir empty) only a sole session is picked, so a command never acts on
// another repo's run by accident. Corrupt files other than an explicit id
// do not block reaching a good session by repo (List skips them), and an
// explicit id still fails strict in Load. But when nothing usable remains
// — every file is corrupt, or the store is unreadable — Resolve must say
// so: collapsing that to "no sessions" would send the operator to start
// a run while a live session's file sits unreadable beside its machine
// and deploy key (docs/recovery.md "Corrupt session file").
func (st Store) Resolve(id, repoDir string) (*Session, error) {
	if id != "" {
		return st.Load(id)
	}
	all, listErr := st.List()
	if len(all) == 0 && listErr != nil {
		return nil, fmt.Errorf("no usable session in %s: %w (fix or delete the named file, see docs/recovery.md)", textbound.DisplayPath(st.Dir), listErr)
	}
	if len(all) == 0 {
		return nil, errors.New("no sessions; start one with: rvm-gauntlet [gauntlet flags]")
	}
	if repoDir == "" {
		if len(all) == 1 {
			return all[0], nil
		}
		return nil, fmt.Errorf("%d sessions and no repo to pick by; give an ID (rvm-gauntlet ls)", len(all))
	}
	// Stat repoDir once: samePath stats both sides per session, so an
	// N-session store paid 2N stats (plus NFC + Lower copies) on every
	// ID-less command. Both paths are classified once here; samePath fast
	// path is a plain compare when both exist.
	if fi, err := os.Stat(filepath.Clean(repoDir)); err == nil {
		for _, s := range all {
			if s.Dir == "" {
				continue
			}
			if si, err := os.Stat(filepath.Clean(s.Dir)); err == nil && os.SameFile(si, fi) {
				return s, nil
			}
		}
	}
	for _, s := range all {
		if samePath(s.Dir, repoDir) {
			return s, nil
		}
	}
	// Restore fallback: a state dir restored from a home backup after a
	// laptop loss (or a repo moved by hand) records the old machine's
	// absolute repo path, which no longer exists here — samePath above
	// already failed on both the gone-path and gone-repo branches. The
	// session's Repo (owner/name) is the one identity that survives the
	// move, and repoDir's repo is read from its own origin remote: when
	// no session's Dir exists anymore but exactly the newest session
	// matches that repo, that session is the restored one. Never across
	// repos (Repo is validated at Save/Load), and only when every
	// candidate's Dir is gone — a live Dir that differs is a real
	// different repo, and the error below keeps the operator in charge.
	if _, err := os.Stat(filepath.Clean(repoDir)); err == nil {
		if repo := repoOfDir(repoDir); repo != "" {
			var newest *Session
			allGone := true
			for _, s := range all {
				if s.Dir != "" {
					if _, err := os.Stat(filepath.Clean(s.Dir)); err == nil {
						allGone = false
						break
					}
				}
				if s.Repo == repo && (newest == nil || s.Created.After(newest.Created)) {
					newest = s
				}
			}
			if allGone && newest != nil {
				return newest, nil
			}
		}
	}
	return nil, fmt.Errorf("no session for %s; give an ID (rvm-gauntlet ls)", textbound.DisplayPath(repoDir))
}

// repoOfDir reads dir's origin remote and returns owner/name when it is a
// GitHub remote, else "". It is the restore fallback's identity check (see
// Resolve): a plain config read, on which no hooks or filters fire.
func repoOfDir(dir string) string {
	for _, candidate := range []string{"remote.origin.url", "remote.origin.pushurl"} {
		out, err := runGitConfig(dir, candidate)
		if err != nil || out == "" {
			continue
		}
		if repo, ok := parseGitHubRemote(out); ok {
			return repo
		}
	}
	return ""
}

// maxGitConfigBytes caps one config value runGitConfig buffers: a remote
// URL is a few hundred bytes, and the .git/config it reads is repo-
// controlled (a restored/moved clone), so an unbounded capture lets a
// planted config value allocate without limit on the Resolve path.
const maxGitConfigBytes = 64 << 10

// runGitConfig runs `git -C dir config --get key` bounded, returning the
// trimmed value or an error. A minimal local helper: session must not
// import gitrepo (cli imports both; the store layer stays free of exec
// plumbing), and a config read executes nothing. It takes the same
// precautions as gitrepo's readers: the full safe-config pins (not just
// fsmonitor/pager), planted GIT_CONFIG_* env stripped so it cannot
// redefine the remote this read reports, process-group kill via execctx
// + WaitDelay on timeout (a plain CommandContext leaves a helper
// grandchild holding the captured pipes past the 10s deadline), and
// capped output so a crafted config value cannot grow this process
// without limit. A config read executes no drivers, so the static
// pins suffice.
func runGitConfig(dir, key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"-C", dir,
		"-c", "core.fsmonitor=false",
		"-c", "core.pager=cat",
		"-c", "core.hooksPath=" + os.DevNull,
		"-c", "core.sshCommand=ssh -oBatchMode=yes",
		"-c", "credential.helper=",
		"-c", "protocol.allow=user",
		"-c", "diff.external=",
		"-c", "core.attributesFile=" + os.DevNull,
		"config", "--get", key,
	}
	cmd := execctx.Command(ctx, "git", args...)
	cmd.Env = sanitizedConfigEnv()
	// Bounded writer, not cmd.Output: git could print an unbounded
	// config value, buffered whole before the 10s ctx stops growth.
	var out bytes.Buffer
	outW := textbound.NewBoundedWriter(&out, maxGitConfigBytes)
	cmd.Stdout = outW
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git config --get %s in %s: %w", key, textbound.DisplayPath(dir), err)
	}
	if err := outW.Err(); err != nil {
		return "", fmt.Errorf("git config --get %s in %s: output exceeds %d bytes: %w", key, textbound.DisplayPath(dir), maxGitConfigBytes, err)
	}
	return strings.TrimSpace(out.String()), nil
}

// sanitizedConfigEnv strips GIT_CONFIG_COUNT/KEY/VALUE/PARAMETERS env
// config, mirroring gitrepo.sanitizedGitEnv: env config outranks repo
// config, so a planted env could redefine remote.origin.url (the value
// this read reports) to spoof the repo Resolve falls back on.
func asciiFoldEqEnv(s, want string) bool {
	if len(s) != len(want) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != want[i] {
			return false
		}
	}
	return true
}

func asciiFoldHasPrefixEnv(s, want string) bool {
	if len(s) < len(want) {
		return false
	}
	return asciiFoldEqEnv(s[:len(want)], want)
}

func sanitizedConfigEnv() []string {
	env := os.Environ()
	strip := false
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if asciiFoldEqEnv(k, "GIT_CONFIG_COUNT") || asciiFoldEqEnv(k, "GIT_CONFIG_PARAMETERS") ||
			asciiFoldHasPrefixEnv(k, "GIT_CONFIG_KEY_") || asciiFoldHasPrefixEnv(k, "GIT_CONFIG_VALUE_") {
			strip = true
			break
		}
	}
	if !strip {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case asciiFoldEqEnv(k, "GIT_CONFIG_COUNT"), asciiFoldEqEnv(k, "GIT_CONFIG_PARAMETERS"):
			continue
		case asciiFoldHasPrefixEnv(k, "GIT_CONFIG_KEY_"), asciiFoldHasPrefixEnv(k, "GIT_CONFIG_VALUE_"):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// parseGitHubRemote extracts owner/name from a GitHub remote URL (ssh or
// https), mirroring gitrepo's parser and regex exactly (session cannot
// import gitrepo without the store layer depending on exec plumbing).
var githubRemoteRe = regexp.MustCompile(`^(?:https://|ssh://)?(?:git@)?github\.com[:/]([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

func parseGitHubRemote(url string) (string, bool) {
	m := githubRemoteRe.FindStringSubmatch(strings.TrimSpace(url))
	if m == nil {
		return "", false
	}
	owner, name, _ := strings.Cut(m[1], "/")
	if owner == "." || owner == ".." || name == "." || name == ".." {
		return "", false
	}
	return m[1], true
}

// samePath compares two directory paths for equality. When both exist,
// os.SameFile decides: it is correct on case-insensitive filesystems (the
// macOS default, a claimed platform — "/Users/x/Repo" and "/Users/x/repo"
// are one directory there and byte equality would miss the session),
// through symlinks, and on case-sensitive filesystems alike — a capability
// probe, no GOOS branch. When either path is gone (a moved/deleted repo),
// fall back to NFC byte equality: macOS filesystems present names in NFD
// while git or config may carry NFC (or vice versa), so byte equality alone
// would miss "…/café" vs "…/cafe\u0301". Clean collapses trailing slashes
// and "." segments in both branches. A case-only difference between two
// gone paths never matches here: on a case-insensitive filesystem both
// spellings stat to the same entry (or both fail), so the SameFile branch
// above already decided; on a case-sensitive one two gone spellings that
// differ only by case are distinct directories, and probing the lowercase
// form (which may exist as a third, unrelated directory) would equate
// repos that never shared a directory.
func samePath(a, b string) bool {
	ac, bc := filepath.Clean(a), filepath.Clean(b)
	if ai, err := os.Stat(ac); err == nil {
		if bi, err := os.Stat(bc); err == nil && os.SameFile(ai, bi) {
			return true
		}
	}
	return norm.NFC.String(ac) == norm.NFC.String(bc)
}

// maxVersionLen bounds a recorded version; release tags are far shorter.
const maxVersionLen = 64

// validVersion reports whether v is empty or a plain version string (a
// release tag, or "dev"), safe to print in ls.
func validVersion(v string) bool {
	if len(v) > maxVersionLen {
		return false
	}
	for _, r := range v {
		if !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '-' || r == '+' || r == '_') {
			return false
		}
	}
	return true
}
