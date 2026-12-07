// Package session stores rvm-gauntlet sessions as JSON files, one per remote run.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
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
}

// Transports a session reaches its machine by.
const (
	TransportTailcat = "tailcat"
	TransportSSH     = "ssh"
)

// NewID names a session by its start time in UTC, which also sorts sessions by age.
// UTC (not local time) keeps the ID unique and ordered across DST transitions: in a fall-back
// repeated hour two distinct instants share one local wall time, and a year-less local ID
// collides a year apart and sorts after the next January. The full year preserves that order
// indefinitely; no stored local offset can freeze a DST-dependent value.
func NewID(t time.Time) string { return t.UTC().Format("20060102-150405") }

// validID reports whether id is a NewID-shaped name. IDs become file names and remote path fragments, so
// a traversal id (../evil, a/b) must never reach the filesystem; Remove of a missing well-formed id stays fine.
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

// DefaultStore is $XDG_STATE_HOME/rvm-gauntlet, else ~/.local/state/rvm-gauntlet. Per the XDG
// spec a relative XDG_STATE_HOME is ignored, so sessions never silently move with the cwd.
func DefaultStore() Store {
	if d := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); filepath.IsAbs(d) {
		return Store{filepath.Join(d, "rvm-gauntlet")}
	}
	home, _ := os.UserHomeDir()
	return Store{filepath.Join(home, ".local", "state", "rvm-gauntlet")}
}

// validBackend mirrors the backend registry in internal/backend (which imports this
// package, so the list cannot live there). Adding a backend means adding its name here;
// backend's registry test pins the two lists together.
func validBackend(name string) bool {
	switch name {
	case "agy", "grok", "ssh":
		return true
	}
	return false
}

func (st Store) path(id string) string { return filepath.Join(st.Dir, id+".json") }

// ValidUTF8 reports whether s is valid UTF-8. Session fields holding paths are stored as
// JSON strings, which cannot represent arbitrary bytes: encoding/json replaces invalid
// bytes with U+FFFD on marshal and unmarshal, silently corrupting a repo path with
// non-UTF-8 bytes (legal on POSIX). Reject such values instead of saving them lossily.
func ValidUTF8(field, v string) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("session %s is not valid UTF-8 (%q): JSON cannot store non-UTF-8 bytes without corruption; rename the path to valid UTF-8", field, v)
	}
	return nil
}

// ErrExists reports a session file already present; SaveNew fails rather than clobbering it.
var ErrExists = errors.New("session already exists")

// save writes s to a unique temp in the store dir and invokes publish(tmpName) to install it.
func (st Store) save(s *Session, publish func(tmp string) error) error {
	if err := ValidateID(s.ID); err != nil {
		return err
	}
	if !validID(s.ID) {
		return fmt.Errorf("invalid session id %q", s.ID)
	}
	for _, f := range []struct{ name, v string }{
		{"id", s.ID}, {"backend", s.Backend}, {"agent", s.Agent}, {"transport", s.Transport},
		{"addr", s.Addr}, {"user", s.User}, {"branch", s.Branch}, {"base", s.Base},
		{"repo", s.Repo}, {"dir", s.Dir}, {"workdir", s.Workdir},
	} {
		if err := ValidUTF8(f.name, f.v); err != nil {
			return err
		}
	}
	for i, a := range s.Args {
		if err := ValidUTF8("args", a); err != nil {
			return fmt.Errorf("%w (args[%d])", err, i)
		}
	}
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(st.Dir, s.ID+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful publish
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return publish(tmp.Name())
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

// Remove deletes the session file; a missing file is not an error.
func (st Store) Remove(id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	if !validID(id) {
		return fmt.Errorf("invalid session id %q", id)
	}
	if err := os.Remove(st.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Exists reports whether a session with this id is stored.
func (st Store) Exists(id string) bool {
	if ValidateID(id) != nil || !validID(id) {
		return false
	}
	_, err := os.Stat(st.path(id))
	return err == nil
}

// Load reads one session. Unknown keys, a filename/id mismatch, an unknown
// backend or transport are corrupt: silently accepting them would act on a
// run this build does not understand. The JSON schema is the compatibility
// contract across versions: keys are only ever added with omitempty, never
// renamed or removed, so a file written by an older release still loads
// (covered by the legacy-file test in legacy_test.go).
func (st Store) Load(id string) (*Session, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	if !validID(id) {
		return nil, fmt.Errorf("invalid session id %q", id)
	}
	b, err := os.ReadFile(st.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no session %s", id)
	}
	if err != nil {
		return nil, err
	}
	var s Session
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("session %s is corrupt: %w", id, err)
	}
	if err := ValidateID(s.ID); err != nil || s.ID != id {
		return nil, fmt.Errorf("session %s is corrupt: stored id %q does not match", id, s.ID)
	}
	switch {
	case !validID(s.ID):
		return nil, fmt.Errorf("invalid session id %q", s.ID)
	case !validBackend(s.Backend):
		return nil, fmt.Errorf("session %s is corrupt: unknown backend %q", id, s.Backend)
	case s.Transport != "" && s.Transport != TransportTailcat && s.Transport != TransportSSH:
		return nil, fmt.Errorf("session %s is corrupt: unknown transport %q", id, s.Transport)
	}
	return &s, nil
}

// List returns all sessions, newest first.
func (st Store) List() ([]*Session, error) {
	ents, err := os.ReadDir(st.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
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
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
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
	for _, s := range all {
		if samePath(s.Dir, repoDir) {
			return s, nil
		}
	}
	return nil, fmt.Errorf("no session for %s; give an ID (rvm-gauntlet ls)", repoDir)
}

// samePath compares two directory paths for equality after NFC normalization. macOS
// filesystems present names in NFD while git or config may carry NFC (or vice versa);
// byte equality would miss "…/café" vs "…/cafe\u0301" and pick no session (or the wrong
// one when repoDir is empty). Clean also collapses trailing slashes and "." segments.
func samePath(a, b string) bool {
	return norm.NFC.String(filepath.Clean(a)) == norm.NFC.String(filepath.Clean(b))
}
