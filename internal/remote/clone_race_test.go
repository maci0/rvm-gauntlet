package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupCloneRaceConverges: two setup.sh runs racing before either has
// a checkout must not fail the loser with "destination already exists" —
// a plain clone into $WORKDIR made the racing retry error out (and the
// launch rollback then wiped the winner's checkout). Cloning into a
// per-process temp and renaming into place converges: both runs exit 0
// and one whole checkout remains. The git stub performs a real clone
// (local path) with a delay so the race window is wide.
func TestSetupCloneRaceConverges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git needed for the clone race")
	}
	home := t.TempDir()
	src := filepath.Join(home, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(src, "init", "-q", "-b", "main")
	run(src, "commit", "-q", "--allow-empty", "-m", "base")

	// git stub: delegate clone to real git over the local src, slowly;
	// everything else succeeds trivially (has-session fails: no tmux run).
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit, _ := exec.LookPath("git")
	stub := "#!/bin/bash\n" +
		"if [ \"$1\" = clone ]; then sleep 0.3; exec " + realGit + " clone -q --branch main " + src + " \"${@: -1}\"; fi\n" +
		"if [ \"$1\" = remote ]; then echo \"https://github.com/o/r.git\"; exit 0; fi\n" +
		"exit 0\n"
	for _, name := range []string{"git", "tmux", "curl", "sha256sum"} {
		body := []byte(stub)
		if name == "tmux" {
			body = []byte("#!/bin/bash\nif [ \"$1\" = has-session ]; then exit 1; fi\nexit 0\n")
		} else if name != "git" {
			body = []byte("#!/bin/bash\nexit 0\n")
		}
		if err := os.WriteFile(filepath.Join(bin, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := filepath.Join(home, ".sortie", "id9")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(home, ".sortie", "id9", "r")
	for name, body := range map[string][]byte{
		"setup.sh": Setup(),
		"vars": Vars{ID: "id9", Dir: d, Repo: "o/r", Branch: "main",
			Workdir: "~/.sortie/id9/r"}.Render(),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	setup := func() error {
		cmd := exec.Command("bash", filepath.Join(d, "setup.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		_, err := cmd.CombinedOutput()
		return err
	}
	errs := make(chan error, 2)
	go func() { errs <- setup() }()
	go func() { errs <- setup() }()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("racing setup.sh: %v (loser must converge, not fail on the winner's checkout)", err)
		}
	}
	if _, err := os.Stat(filepath.Join(work, ".git")); err != nil {
		t.Fatalf("checkout missing after race: %v", err)
	}
	// No temp clone dirs left behind in $D.
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "clone-") {
			t.Errorf("leftover clone temp %q in session dir", e.Name())
		}
	}
}
