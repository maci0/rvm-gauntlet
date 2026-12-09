package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wait fails closed on runState output outside its "running" / "exited
// N" / "gone" protocol: a remote anomaly (banner bleeding into stdout, a
// wrapped exit-code file) must not reset the miss counter and wait forever.
func TestWaitRejectsUnknownRunState(t *testing.T) {
	f := newFixture(t)
	// Without exit-code runState takes the tmux branch; the tmux stub
	// (first on the remote PATH) prints garbage and exits 0, which
	// runState returns verbatim.
	if err := os.Remove(filepath.Join(f.remoteD, "exit-code")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(f.remoteD, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\necho banner-garbage\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := f.run("wait", "--interval", "10ms", f.s.ID)
	if err == nil || !strings.Contains(err.Error(), "bad run state") {
		t.Fatalf("wait = %v, want bad-run-state error", err)
	}
}
