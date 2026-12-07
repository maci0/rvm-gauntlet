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

// Save writes s atomically, so a crash never leaves a half-written session behind.
func (st Store) Save(s *Session) error {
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
	defer os.Remove(tmp.Name()) // no-op after the rename succeeds
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), st.path(s.ID))
}

// Remove deletes the session file; a missing file is not an error.
func (st Store) Remove(id string) error {
	if err := os.Remove(st.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Exists reports whether a session with this id is stored.
func (st Store) Exists(id string) bool {
	_, err := os.Stat(st.path(id))
	return err == nil
}

// Load reads one session. Unknown keys, a filename/id mismatch, an unknown
// backend or transport are corrupt: silently accepting them would act on a
// run this build does not understand.
func (st Store) Load(id string) (*Session, error) {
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
	switch {
	case s.ID != id:
		return nil, fmt.Errorf("session %s is corrupt: file records id %q", id, s.ID)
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
		if s.Dir == repoDir {
			return s, nil
		}
	}
	return nil, fmt.Errorf("no session for %s; give an ID (rvm-gauntlet ls)", repoDir)
}
