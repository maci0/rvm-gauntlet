package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRemoveRerunAfterWipe proves rm converges when a previous rm already
// wiped the machine and saved the log, then died before forgetting the
// session (crash or Ctrl-C in the last steps). Re-running rm must succeed:
// the gone session dir is already the wiped state, and the saved log — now
// the only copy — must not be truncated by a first empty save.
func TestRemoveRerunAfterWipe(t *testing.T) {
	f := newFixture(t)
	// First rm: drains log, checks work, wipes. Machine work is pulled so rm proceeds.
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if err := f.run("rm", f.s.ID); err != nil {
		t.Fatalf("first rm: %v", err)
	}
	// Crash window: machine wiped and log saved, session file survived.
	if err := f.app.Store.Save(f.s); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(f.app.Store.Dir, "logs", f.s.ID+".log")
	if b, _ := os.ReadFile(logPath); string(b) != "review log\n" {
		t.Fatalf("log after first rm = %q, want saved log", b)
	}
	if err := f.run("rm", f.s.ID); err != nil {
		t.Fatalf("second rm (rerun after wipe): %v", err)
	}
	if f.app.Store.Exists(f.s.ID) {
		t.Error("second rm kept the session; rerun must converge to removed")
	}
	if b, _ := os.ReadFile(logPath); !strings.Contains(string(b), "review log") {
		t.Errorf("rerun truncated the only saved log: %q", b)
	}
	// Third rm: no session anywhere; must not resurrect or destroy the log.
	_ = f.run("rm", f.s.ID)
	if b, _ := os.ReadFile(logPath); !strings.Contains(string(b), "review log") {
		t.Errorf("third rm damaged the saved log: %q", b)
	}
}
