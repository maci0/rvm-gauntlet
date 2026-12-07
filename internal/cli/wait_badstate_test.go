package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wait must fail closed on runState output outside the "running" /
// "exited N" / "gone" protocol runState constructs: a remote anomaly
// (banner bleeding into stdout, a wrapped exit-code file) previously
// reset the miss counter in the default branch and waited forever.
func TestWaitRejectsUnknownRunState(t *testing.T) {
	f := newFixture(t)
	// Remove the finished run's exit-code so runState takes the tmux
	// branch, then stub tmux (first on the remote PATH) to emit garbage
	// stdout and exit 0, so runState returns that garbage verbatim.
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
