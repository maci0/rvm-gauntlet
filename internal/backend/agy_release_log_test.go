package backend

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestAgyReleaseFailureKeepsLog: a failed release (broken tmux) must not
// delete the agy log first: Status classifies Refused/Failed from it, and
// the caller keeps the session for a retry after a failed Release, so the
// evidence must survive the failure it explains.
func TestAgyReleaseFailureKeepsLog(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	a := agy{}
	stubTmux(t, 2) // broken tmux: has-session exits 2
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(cache, "rvm-gauntlet", "agy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agyLogPath(s), []byte("RESOURCE_EXHAUSTED\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Release(context.Background(), s); err == nil {
		t.Fatal("Release with broken tmux succeeded, want error")
	}
	if _, err := os.Stat(agyLogPath(s)); err != nil {
		t.Errorf("failed Release deleted the agy log (%v)", err)
	}
}
