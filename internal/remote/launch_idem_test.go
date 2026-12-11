package remote

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLaunchScriptRerun proves launch.sh's one-shot claim: a replay after an
// ambiguous launch, and one beside a live profile, must not start the profile
// twice (duplicate cluster joins, container runs, uploads). The profile runs in
// the --image path (no BASHPID), so the test needs no Linux-only shell feature.
func TestLaunchScriptRerun(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id9")
	bin := filepath.Join(home, "bin")
	for _, p := range []string{d, bin} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Non-empty Args and an env file: bash 3.2 (macOS) treats an empty
	// array expansion as unbound, and the guard is what this test exercises.
	vars := Vars{ID: "id9", Dir: "~/.sortie/id9", Image: "ghcr.io/o/img:1", Args: []string{"a"}}
	for name, body := range map[string][]byte{
		"profile":   []byte("#!/bin/sh\nexit 0\n"),
		"launch.sh": Launch(),
		"vars":      vars.Render(),
		"env":       []byte("K=v\n"),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	docker := "#!/bin/sh\n[ \"$1\" = info ] && exit 0\necho ran >> \"$HOME/calls\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(d, "launch.sh"), "run")
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin", "SHELL=/bin/true"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("launch.sh run: %v\n%s", err, out)
		}
	}
	calls := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(home, "calls"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return string(b)
	}
	run()
	if got := calls(); got != "ran\n" {
		t.Fatalf("first launch.sh calls=%q, want one profile run", got)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "exit-code")); string(b) != "0\n" {
		t.Fatalf("exit-code = %q, want %q", b, "0\n")
	}
	run()
	if got := calls(); got != "ran\n" {
		t.Errorf("second launch.sh re-ran the profile: calls=%q, want one run", got)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "exit-code")); string(b) != "0\n" {
		t.Errorf("exit-code after rerun = %q, want untouched %q", b, "0\n")
	}
	// A replay while the profile is still going is a no-op too: the claim
	// precedes the profile.
	if err := os.Remove(filepath.Join(d, "exit-code")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "running"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run()
	if got := strings.Count(calls(), "ran"); got != 1 {
		t.Errorf("launch.sh re-ran the profile during a live run: calls=%q", calls())
	}
}

// TestRunScriptReleasesClaimWithoutWorkdir pins the claim release: a run that
// cannot enter the workdir started nothing, so its marker must go, or every
// launch retry (a recycled cloud VM's wiped /workspace) is a silent no-op and
// wait blocks on an exit-code nothing will write.
func TestRunScriptReleasesClaimWithoutWorkdir(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id8")
	for _, p := range []string{filepath.Join(d, "bin"), filepath.Join(home, "work")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	vars := Vars{ID: "id8", Dir: "~/.sortie/id8", Workdir: "~/work", Args: []string{"review"}}
	for name, body := range map[string][]byte{
		"bin/gauntlet": []byte("#!/bin/bash\necho ran >> \"$HOME/calls\"\nexit 0\n"),
		"run.sh":       Run(),
		"vars":         vars.Render(),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func() error {
		t.Helper()
		cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Logf("run.sh output: %s", out)
		}
		return err
	}
	work := filepath.Join(home, "work")
	if err := os.Remove(work); err != nil {
		t.Fatal(err)
	}
	if err := run(); err == nil {
		t.Fatal("run.sh without a workdir exited 0, want a failure")
	}
	if _, err := os.Stat(filepath.Join(d, "running")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run.sh kept its claim after failing to enter the workdir: %v", err)
	}
	// The retry that repairs the machine runs gauntlet once.
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatalf("run.sh after the workdir came back: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "calls")); string(b) != "ran\n" {
		t.Errorf("retry calls=%q, want one gauntlet run", b)
	}
}
