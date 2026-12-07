// Package session stores rvm-gauntlet sessions as JSON files, one per remote run.
package session

import (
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

	"github.com/maci0/rvm-gauntlet/internal/retry"
)

// Session is one remote run.
type Session struct {
	ID          string    `json:"id"`
	Backend     string    `json:"backend"`
	Agent       string    `json:"agent,omitempty"`     // grok: background composer id; agy: local tmux session
	Transport   string    `json:"transport,omitempty"` // TransportTailcat or TransportSSH
	Addr        string    `json:"addr,omitempty"`      // tailcat address, or host:port for TransportSSH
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
	// DialRetry, when non-nil, bounds vm.Dial's retries. Never persisted: it is a
	// per-process knob so tests can fail an unreachable machine fast instead of
	// mutating a global (which would race parallel dials in `ls`).
	DialRetry *retry.Policy `json:"-"`
}

// Transports a session reaches its machine by.
const (
	TransportTailcat = "tailcat"
	TransportSSH     = "ssh"
)

// RegExp patterns for persisted session fields. Session files are written by
// this tool but read back by later invocations that interpolate ID, Addr,
// User, Workdir and Base into remote shell commands, local paths and dial
// calls; a crafted file must not reach those sinks unchecked.
var tailcatAddrPattern = regexp.MustCompile(`^tc[A-Za-z0-9_-]{20,}$`)

// ValidID reports whether id has the form NewID produces or the legacy
// MMDD-HHMMSS form still found in stored sessions. This is the one ID shape
// gate: validate, checkID and the store entry points all use it, so a file
// that saves can always load back.
func ValidID(id string) bool { return validID(id) }

func hasControl(s string) bool {
	for _, r := range s {
		// C0/C1 controls (incl. NEL U+0085) plus invisible format chars that
		// have no business in ids, paths, branches or shell-bound fields:
		// bidi controls, zero-width/format chars, soft hyphen, and the
		// interlinear annotation controls. Without this a crafted session
		// file smuggles look-alike text past display and log review into
		// remote shell commands.
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == 0xad || r == 0x061c || r == 0x180e ||
			(r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) ||
			(r >= 0x2060 && r <= 0x206f) || r == 0xfeff || r == 0xfff9 ||
			r == 0xfffa || r == 0xfffb {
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

func isHex(s string) bool {
	// 7..64: short forms (7+) are what git itself prints for abbreviated ids;
	// legacy files in the wild carry them, so they must stay loadable.
	if len(s) < 7 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F') {
			return false
		}
	}
	return true
}

// validate checks every field a later command acts on. Empty fields stay
// allowed so minimal/legacy session files still load; a present field must
// be well-formed.
func (s *Session) validate() error {
	if !ValidID(s.ID) {
		return fmt.Errorf("bad session id %q", s.ID)
	}
	if !validBackend(s.Backend) {
		return fmt.Errorf("unknown backend %q", s.Backend)
	}
	switch s.Transport {
	case "", TransportTailcat, TransportSSH:
	default:
		return fmt.Errorf("unknown transport %q", s.Transport)
	}
	if !validTransportForBackend(s.Backend, s.Transport, s.Addr) {
		return fmt.Errorf("transport %q does not match backend %q for addr %q", s.Transport, s.Backend, s.Addr)
	}
	for _, f := range []struct{ name, val string }{
		{"addr", s.Addr}, {"user", s.User}, {"agent", s.Agent}, {"branch", s.Branch},
		{"base", s.Base}, {"repo", s.Repo}, {"dir", s.Dir}, {"workdir", s.Workdir},
	} {
		if hasControl(f.val) {
			return fmt.Errorf("%s contains control characters", f.name)
		}
	}
	for _, a := range s.Args {
		if hasControl(a) {
			return errors.New("args contain control characters")
		}
	}
	if s.Base != "" && !isHex(s.Base) {
		return fmt.Errorf("bad base commit %q", s.Base)
	}
	if s.Repo != "" {
		owner, name, ok := strings.Cut(s.Repo, "/")
		if !ok || owner == "" || name == "" || strings.Contains(name, "/") ||
			owner == "." || owner == ".." || name == "." || name == ".." {
			return fmt.Errorf("bad repo %q", s.Repo)
		}
		for _, r := range s.Repo {
			if r != '/' && !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || r == '.' || r == '_' || r == '-') {
				return fmt.Errorf("bad repo %q", s.Repo)
			}
		}
	}
	if s.Branch != "" && (strings.HasPrefix(s.Branch, "-") || strings.Contains(s.Branch, "..") ||
		strings.ContainsAny(s.Branch, " ~^:?*[") || strings.Contains(s.Branch, "\\")) {
		return fmt.Errorf("bad branch %q", s.Branch)
	}
	// A repo path may legally start with a space (see gitrepo.Git), which IsAbs
	// would call relative; judge absoluteness past any leading spaces.
	if s.Dir != "" && !filepath.IsAbs(strings.TrimLeft(s.Dir, " ")) {
		return fmt.Errorf("dir %q is not absolute", s.Dir)
	}
	if s.Workdir != "" {
		if s.Workdir != "~" && !strings.HasPrefix(s.Workdir, "~/") && !strings.HasPrefix(s.Workdir, "/") {
			return fmt.Errorf("bad workdir %q", s.Workdir)
		}
		for _, seg := range strings.Split(s.Workdir, "/") {
			if seg == ".." {
				return fmt.Errorf("workdir %q contains ..", s.Workdir)
			}
		}
	}
	for _, f := range []struct{ name, val string }{{"user", s.User}, {"agent", s.Agent}} {
		if strings.HasPrefix(f.val, "-") || strings.ContainsAny(f.val, " /@;") || strings.IndexFunc(f.val, unicode.IsSpace) >= 0 {
			return fmt.Errorf("bad %s %q", f.name, f.val)
		}
	}
	switch s.Transport {
	case TransportSSH:
		if s.Addr != "" {
			host, port, err := net.SplitHostPort(s.Addr)
			n, perr := strconv.Atoi(port)
			if err != nil || host == "" || perr != nil || n < 1 || n > 65535 {
				return fmt.Errorf("bad addr %q", s.Addr)
			}
			// Addr must be in the canonical form parseHost stores —
			// lowercase/punycode host, canonical port — or the file
			// loads but dials/validates a different host than
			// known_hosts recorded. Re-joining must round-trip.
			if canon := canonicalSSHAddr(host, n); canon == "" || canon != s.Addr {
				return fmt.Errorf("bad addr %q", s.Addr)
			}
		}
	case TransportTailcat:
		if s.Addr != "" && !tailcatAddrPattern.MatchString(s.Addr) {
			return fmt.Errorf("bad addr %q", s.Addr)
		}
	}
	return nil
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

// validID reports whether id is a NewID-shaped name (see ValidID). IDs become
// file names and remote path fragments, so a traversal id (../evil, a/b) must
// never reach the filesystem; Remove of a missing well-formed id stays fine.
func validID(id string) bool {
	var dash int
	switch len(id) {
	case 11: // legacy MMDD-HHMMSS, still found in stored sessions and tests
		dash = 4
	case 15: // NewID YYYYMMDD-HHMMSS
		dash = 8
	default:
		return false
	}
	for i, c := range id {
		if i == dash {
			if c != '-' {
				return false
			}
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ValidateID reports whether id is safe as a file name and inside shell commands. Session files
// are local state: a crafted one must not turn a later attach/rm/pull into path traversal (Load,
// bundle, log paths) or remote shell injection (sessionDir, tmux names), so IDs are a short
// alphanumeric/dash/underscore token starting alphanumeric.
func ValidateID(id string) error {
	if len(id) == 0 || len(id) > 64 {
		return fmt.Errorf("invalid session id %q", id)
	}
	for i, r := range id {
		alnum := r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !alnum && r != '-' && r != '_' {
			return fmt.Errorf("invalid session id %q", id)
		}
		if i == 0 && !alnum {
			return fmt.Errorf("invalid session id %q", id)
		}
	}
	return nil
}

// Store is a directory of session files.
type Store struct{ Dir string }

// HomeDir returns the user's home directory, treating an empty result as an
// error: os.UserHomeDir can return ("", nil) with $HOME empty-but-set, and
// filepath.Join("", ...) is then cwd-relative — the silent cwd dependence
// the XDG rule in DefaultStore exists to prevent. Callers building paths
// from the home must not ignore the error.
func HomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil && home == "" {
		err = errors.New("home directory is empty")
	}
	return home, err
}

// DefaultStore is $XDG_STATE_HOME/rvm-gauntlet, else ~/.local/state/rvm-gauntlet. Per the XDG
// spec a relative XDG_STATE_HOME is ignored, so sessions never silently move with the cwd.
// With no home directory at all (HOME unset and no passwd entry) the fallback would be a
// cwd-relative ".local/state/..." — the same silent cwd dependence the XDG rule exists to
// prevent — so use the system temp dir, where the store at least stays put across cwd changes.
func DefaultStore() Store {
	if d := strings.Trim(os.Getenv("XDG_STATE_HOME"), " \t\r\n"); filepath.IsAbs(d) {
		return Store{filepath.Join(d, "rvm-gauntlet")}
	}
	home, err := HomeDir()
	if err != nil {
		return Store{filepath.Join(os.TempDir(), "rvm-gauntlet-state")}
	}
	return Store{filepath.Join(home, ".local", "state", "rvm-gauntlet")}
}

// KnownBackends are the backend names this build can load sessions for. session is a
// lower layer than backend (backend imports session), so the list lives here and
// backend's registry can be built only from these names: backend.Register panics on
// any other name, which keeps the session file contract and the registry in one place.
var KnownBackends = []string{"agy", "grok", "ssh"}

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

func validBackend(name string) bool {
	for _, n := range KnownBackends {
		if n == name {
			return true
		}
	}
	return false
}

func (st Store) path(id string) string { return filepath.Join(st.Dir, id+".json") }

// syncDir fsyncs dir so a rename/link/create inside it survives power loss.
// Without it a crash can leave the directory entry absent or stale even
// though the file data was flushed: the session record (agent id, deploy
// key id, addr) would be lost and its machine/key leaked with no handle
// left to release them. Callers surface a failure instead of reporting
// durable success: a rejected directory sync must not pass as saved.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("session store %s: sync dir: %w", dir, err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("session store %s: sync dir: %w", dir, err)
	}
	return nil
}

// validUTF8 reports whether s is valid UTF-8. Session fields holding paths are stored as
// JSON strings, which cannot represent arbitrary bytes: encoding/json replaces invalid
// bytes with U+FFFD on marshal and unmarshal, silently corrupting a repo path with
// non-UTF-8 bytes (legal on POSIX). Reject such values instead of saving them lossily.
func validUTF8(field, v string) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("session %s is not valid UTF-8 (%q): JSON cannot store non-UTF-8 bytes without corruption; rename the path to valid UTF-8", field, v)
	}
	return nil
}

// ErrExists reports a session file already present; SaveNew fails rather than clobbering it.
var ErrExists = errors.New("session already exists")

// checkID is the one ID gate every store entry point applies: ValidateID (safe token shape)
// plus validID (NewID-shaped), so Save/Load/Remove/Exists cannot drift apart on what counts
// as a session ID.
func checkID(id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if !validID(id) {
		return fmt.Errorf("invalid session id %q", id)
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

// validUTF8Fields checks every string field (and each arg) is valid UTF-8.
func (s *Session) validUTF8Fields() error {
	for _, f := range []struct{ name, v string }{
		{"id", s.ID}, {"backend", s.Backend}, {"agent", s.Agent}, {"transport", s.Transport},
		{"addr", s.Addr}, {"user", s.User}, {"branch", s.Branch}, {"base", s.Base},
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
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return fmt.Errorf("session store %s: %w", st.Dir, err)
	}
	// MkdirAll does not tighten a pre-existing wider state dir; do.
	if err := os.Chmod(st.Dir, 0o700); err != nil {
		return fmt.Errorf("session store %s: %w", st.Dir, err)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("session %s: marshal: %w", s.ID, err)
	}
	tmp, err := os.CreateTemp(st.Dir, s.ID+".*.tmp")
	if err != nil {
		return fmt.Errorf("session %s temp in %s: %w", s.ID, st.Dir, err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful publish
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("session %s write: %w", s.ID, err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("session %s chmod: %w", s.ID, err)
	}
	// Flush before publishing: an acknowledged session that a power loss
	// rolls back to empty would be "corrupt", stranding its machine and
	// deploy key (see syncDir). The temp name is unique, so a failed sync
	// leaves the previous session file untouched.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("session %s sync: %w", s.ID, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("session %s close: %w", s.ID, err)
	}
	if err := publish(tmp.Name()); err != nil {
		return fmt.Errorf("session %s publish: %w", s.ID, err)
	}
	if err := syncDir(st.Dir); err != nil {
		return fmt.Errorf("session %s: %w", s.ID, err)
	}
	return nil
}

// Save writes s atomically, so a crash never leaves a half-written session behind.
func (st Store) Save(s *Session) error {
	return st.save(s, func(tmp string) error { return os.Rename(tmp, st.path(s.ID)) })
}

// SaveNew is Save that fails with ErrExists instead of overwriting an existing file. It closes
// the Exists-then-create TOCTOU between concurrent processes starting a session in the same second:
// the link is atomic, so exactly one racer installs its file.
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

// Claim atomically creates the session file for s, failing with ErrExists if
// the ID is already taken. Two launches in the same second compute the same
// ID; Exists+Save would let both proceed and overwrite each other's session
// file, leaking one machine. Later saves for a claimed session use Save
// (overwrite). Same gates and durability as save: checkID, 0700 tightening,
// flush + directory sync before success is reported.
func (st Store) Claim(s *Session) error {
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
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return fmt.Errorf("session store %s: %w", st.Dir, err)
	}
	// MkdirAll does not tighten a pre-existing wider state dir; do (save path).
	if err := os.Chmod(st.Dir, 0o700); err != nil {
		return fmt.Errorf("session store %s: %w", st.Dir, err)
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("session %s: marshal: %w", s.ID, err)
	}
	f, err := os.OpenFile(st.path(s.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: session %s", ErrExists, s.ID)
		}
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(st.path(s.ID))
		return fmt.Errorf("session %s write: %w", s.ID, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(st.path(s.ID))
		return fmt.Errorf("session %s sync: %w", s.ID, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(st.path(s.ID))
		return fmt.Errorf("session %s close: %w", s.ID, err)
	}
	if err := syncDir(st.Dir); err != nil {
		os.Remove(st.path(s.ID))
		return fmt.Errorf("session %s: %w", s.ID, err)
	}
	return nil
}

// Remove deletes the session file; a missing file is not an error.
func (st Store) Remove(id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	if err := os.Remove(st.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("session %s remove: %w", id, err)
	}
	if err := syncDir(st.Dir); err != nil {
		return fmt.Errorf("session %s: %w", id, err)
	}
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
	b, err := os.ReadFile(st.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no session %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("session %s: %w", id, err)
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
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("session %s is corrupt: %w", id, err)
	}
	if s.ID != id {
		return nil, fmt.Errorf("session %s is corrupt: stored id %q does not match", id, s.ID)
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

// List returns all sessions, newest first.
func (st Store) List() ([]*Session, error) {
	ents, err := os.ReadDir(st.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("session store %s: %w", st.Dir, err)
	}
	var out []*Session
	for _, e := range ents {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		s, err := st.Load(id)
		if err != nil {
			return nil, err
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
	return out, nil
}

// Resolve returns the session named id. Without an id it returns the newest session whose local repo is
// repoDir; outside a repo (repoDir empty) only a sole session is picked, so a command never acts on
// another repo's run by accident.
func (st Store) Resolve(id, repoDir string) (*Session, error) {
	if id != "" {
		return st.Load(id)
	}
	all, err := st.List()
	if err != nil {
		return nil, err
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
	return nil, fmt.Errorf("no session for %s; give an ID (rvm-gauntlet ls)", repoDir)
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
// gone paths also matches when the lowercase form exists: on a
// case-insensitive filesystem that is the spelling a lookup would have
// found the directory under, and on a case-sensitive one the folded path
// existing proves it is not a distinct directory.
func samePath(a, b string) bool {
	ac, bc := filepath.Clean(a), filepath.Clean(b)
	if ai, err := os.Stat(ac); err == nil {
		if bi, err := os.Stat(bc); err == nil && os.SameFile(ai, bi) {
			return true
		}
	}
	na, nb := norm.NFC.String(ac), norm.NFC.String(bc)
	if na == nb {
		return true
	}
	if strings.EqualFold(na, nb) {
		if _, errA := os.Stat(na); errA != nil {
			if _, errB := os.Stat(nb); errB != nil {
				if _, err := os.Stat(strings.ToLower(na)); err == nil {
					return true
				}
			}
		}
	}
	return false
}
