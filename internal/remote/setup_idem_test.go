package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupScriptRerun proves setup.sh is safe to run twice: when the run already launched
// (tmux session live, or exit-code recorded) a rerun exits 0 without starting gauntlet again.
func TestSetupScriptRerun(t *testing.T) {
	home := t.TempDir()
	d := filepath.Join(home, ".rvm", "id9")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubLog := filepath.Join(home, "calls")
	stub := "#!/bin/bash\necho \"$0 $*\" >> \"$HOME/calls\"\nif [ \"$1\" = has-session ]; then exit 0; fi\nexit 0\n"
	for name, body := range map[string][]byte{
		"bin/git": []byte(stub), "bin/tmux": []byte(stub),
		"bin/curl": []byte(stub), "bin/sha256sum": []byte(stub),
		"setup.sh": Setup(),
		"vars":     Vars{ID: "id9", Dir: d, Workdir: filepath.Join(home, "work")}.Render(),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func() error {
		cmd := exec.Command("bash", filepath.Join(d, "setup.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Join(d, "bin") + ":/usr/bin:/bin"}
		_, err := cmd.CombinedOutput()
		return err
	}
	if err := run(); err != nil {
		t.Fatalf("first setup.sh: %v", err)
	}
	if err := run(); err != nil {
		t.Fatalf("second setup.sh: %v (rerun must converge to success, not fail or relaunch)", err)
	}
	b, _ := os.ReadFile(stubLog)
	if strings.Contains(string(b), "new-session") || strings.Contains(string(b), "clone") {
		t.Errorf("rerun relaunched gauntlet:\n%s", b)
	}
	// Finished-run case: no tmux session, but exit-code exists -> still a no-op success.
	// has-session now fails; git must still never be consulted.
	if err := os.WriteFile(filepath.Join(d, "exit-code"), []byte("0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	noTmux := "#!/bin/bash\necho \"$0 $*\" >> \"$HOME/calls\"\nexit 1\n"
	if err := os.WriteFile(filepath.Join(d, "bin", "tmux"), []byte(noTmux), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(stubLog)
	if err := run(); err != nil {
		t.Fatalf("setup.sh after finish: %v", err)
	}
	b, _ = os.ReadFile(stubLog)
	if strings.Contains(string(b), "new-session") {
		t.Errorf("rerun after finish relaunched gauntlet:\n%s", b)
	}
}
