package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/session"
)

// prune forgets only sessions whose agent the provider confirms archived or
// cancelled, and keeps one whose deploy key it cannot delete (no GitHub
// token), so the key is never stranded.
func TestPruneForgetsOnlyConfirmedStoppedSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	st := session.Store{Dir: t.TempDir()}
	for _, s := range []*session.Session{
		{ID: "20261209-100000", Backend: "grok", Agent: "bc-archived", Dir: "/tmp", Repo: "o/r", Profile: "k0s"},
		{ID: "20261209-110000", Backend: "grok", Agent: "bc-keyed", Dir: "/tmp", Repo: "o/r", DeployKeyID: 42},
		{ID: "20261209-120000", Backend: "grok", Agent: "bc-live", Dir: "/tmp", Repo: "o/r", Profile: "k0s"},
	} {
		if err := st.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	old := prunable
	t.Cleanup(func() { prunable = old })
	prunable = func(_ context.Context, _ backend.Backend, s *session.Session) (bool, error) {
		return s.Agent != "bc-live", nil
	}

	out, errOut, code := runJSON(t, st, "-o", "json", "prune")
	if code == 0 {
		t.Errorf("prune exit 0, want an error for the session whose deploy key needs a token")
	}
	if !strings.Contains(errOut, "20261209-110000") || !strings.Contains(errOut, "GitHub token") {
		t.Errorf("stderr = %q, want the keyed session's token error", errOut)
	}
	var got struct {
		Removed []string `json:"removed"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("stdout %q: %v", out, err)
	}
	if len(got.Removed) != 1 || got.Removed[0] != "20261209-100000" {
		t.Errorf("removed = %q, want only the archived session", got.Removed)
	}
	for id, want := range map[string]bool{"20261209-100000": false, "20261209-110000": true, "20261209-120000": true} {
		if st.Exists(id) != want {
			t.Errorf("session %s kept = %t, want %t", id, st.Exists(id), want)
		}
	}
}

// prune probes every stored session through the worker pool and reports the
// failures in store order (newest first), whatever order the probes finish in.
func TestPruneProbesEverySessionAndOrdersErrors(t *testing.T) {
	st := session.Store{Dir: t.TempDir()}
	for _, id := range []string{"20261209-100000", "20261209-110000", "20261209-120000"} {
		created, cerr := time.Parse("20060102-150405", id)
		if cerr != nil {
			t.Fatal(cerr)
		}
		s := &session.Session{ID: id, Backend: "grok", Agent: "bc-" + id, Dir: "/tmp", Repo: "o/r", Profile: "k0s", Created: created}
		if err := st.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	old := prunable
	t.Cleanup(func() { prunable = old })
	var mu sync.Mutex
	probed := map[string]bool{}
	// The newest session's probe finishes last: a pool that appended results as they arrive
	// would report the oldest failure first, the reverse of the store order.
	oldestProbed := make(chan struct{})
	prunable = func(_ context.Context, _ backend.Backend, s *session.Session) (bool, error) {
		mu.Lock()
		probed[s.ID] = true
		mu.Unlock()
		switch s.ID {
		case "20261209-100000":
			defer close(oldestProbed)
			return false, errors.New("provider unreadable")
		case "20261209-120000":
			select {
			case <-oldestProbed:
			case <-time.After(5 * time.Second): // one probe worker would otherwise block here
			}
			return false, errors.New("provider unreadable")
		}
		return false, nil
	}
	_, errOut, code := runJSON(t, st, "-o", "json", "prune")
	if code == 0 {
		t.Errorf("prune exit 0, want an error for the unreadable sessions")
	}
	if len(probed) != 3 {
		t.Errorf("probed %d sessions %v, want all 3", len(probed), probed)
	}
	newest, oldest := strings.Index(errOut, "20261209-120000"), strings.Index(errOut, "20261209-100000")
	if newest < 0 || oldest < 0 || newest > oldest {
		t.Errorf("stderr = %q, want the newest failure first", errOut)
	}
}
