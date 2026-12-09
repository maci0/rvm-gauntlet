package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestRunScriptRerun proves run.sh itself is safe to execute twice: tmux is only
// the usual launcher, and a direct or repeated invocation (replay after an
// ambiguous launch) must not run gauntlet a second time. The first run records
// exit-code; the second must be a no-op that leaves that record untouched.
func TestRunScriptRerun(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id7")
	for _, p := range []string{filepath.Join(d, "bin"), filepath.Join(home, "work")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub := "#!/bin/bash\necho ran >> \"$HOME/calls\"\nexit 0\n"
	vars := Vars{ID: "id7", Dir: "~/.sortie/id7", Workdir: "~/work", Args: []string{"review"}}
	for name, body := range map[string][]byte{
		"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render(),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("run.sh: %v\n%s", err, out)
		}
	}
	run()
	if b, _ := os.ReadFile(filepath.Join(home, "calls")); string(b) != "ran\n" {
		t.Fatalf("first run.sh calls=%q, want one gauntlet run", b)
	}
	run()
	if b, _ := os.ReadFile(filepath.Join(home, "calls")); string(b) != "ran\n" {
		t.Errorf("second run.sh re-ran gauntlet: calls=%q, want exactly one run", b)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "exit-code")); string(b) != "0\n" {
		t.Errorf("exit-code after rerun = %q, want untouched %q", b, "0\n")
	}
	// A rerun while the first run is still going is also a no-op: the
	// in-progress marker appears before gauntlet starts.
	if err := os.Remove(filepath.Join(d, "exit-code")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "running"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run()
	if b, _ := os.ReadFile(filepath.Join(home, "calls")); strings.Count(string(b), "ran") != 1 {
		t.Errorf("run.sh re-ran gauntlet during a live run: calls=%q", b)
	}
}

// TestRunScriptNoShellFallback pins the pane-keepalive exec: with SHELL
// unset or stale, run.sh must exec the running bash ($BASH), never $0
// (the script path: re-running it hits the one-shot guard and the pane
// dies over the exit message).
func TestRunScriptNoShellFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test needs a POSIX shell")
	}
	src, err := os.ReadFile("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "${SHELL:-$0}") {
		t.Error("run.sh falls back to $0 (the script path); exec must use $BASH")
	}
	if !strings.Contains(string(src), "${BASH") {
		t.Error("run.sh lacks the $BASH pane-keepalive fallback")
	}
}
