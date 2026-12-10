package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
