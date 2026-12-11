package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupCloneStaleBreakDoesNotNest: a racer that wins mkdir can be
// paused before it moves .git; the other racer's ~1s poll then times out,
// clears the claim and publishes first. The first racer wakes up and
// publishes into the second's checkout, so its moves must not nest a tree
// there (.git/.git, pkg/pkg). The mv stub delays only .git, forcing that
// interleaving.
func TestSetupCloneStaleBreakDoesNotNest(t *testing.T) {
	machineOnly(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git needed for the clone race")
	}
	realMv := "/bin/mv"
	if _, err := os.Stat(realMv); err != nil {
		realMv = "/usr/bin/mv"
	}
	if _, err := os.Stat(realMv); err != nil {
		t.Skip("mv needed for the clone race")
	}
	home := t.TempDir()
	src := filepath.Join(home, "src")
	if err := os.MkdirAll(filepath.Join(src, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(src, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(src, "pkg", "file"), []byte("content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(src, "add", ".")
	run(src, "commit", "-q", "-m", "base")

	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// .git lands after the loser's ten 0.1s polls (~1s) have expired.
	gitStub := "#!/bin/bash\n" +
		"if [ \"$1\" = clone ]; then exec " + realGit + " clone -q --branch main " + src + " \"${@: -1}\"; fi\n" +
		"if [ \"$1\" = remote ]; then echo \"https://github.com/o/r.git\"; exit 0; fi\n" +
		"exit 0\n"
	mvStub := "#!/bin/bash\n" +
		"for a in \"$@\"; do case \"$a\" in */.git) sleep 2 ;; esac; done\n" +
		"exec " + realMv + " \"$@\"\n"
	tmuxStub := "#!/bin/bash\nif [ \"$1\" = has-session ]; then exit 1; fi\nexit 0\n"
	okStub := "#!/bin/bash\nexit 0\n"
	for name, body := range map[string]string{
		"git": gitStub, "mv": mvStub, "tmux": tmuxStub, "curl": okStub, "sha256sum": okStub,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := filepath.Join(home, ".sortie", "idn")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(d, "r")
	for name, body := range map[string][]byte{
		"setup.sh": Setup(),
		"vars": Vars{ID: "idn", Dir: d, Repo: "o/r", Branch: "main",
			Workdir: "~/.sortie/idn/r"}.Render(),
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
			t.Fatalf("racing setup.sh: %v (both must converge on one checkout)", err)
		}
	}
	for _, nested := range []string{".git/.git", "pkg/pkg"} {
		if _, err := os.Stat(filepath.Join(work, nested)); err == nil {
			t.Errorf("racer nested its tree at %s", nested)
		}
	}
	if _, err := os.Stat(filepath.Join(work, "pkg", "file")); err != nil {
		t.Fatalf("checkout missing pkg/file after race: %v", err)
	}
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "clone-") {
			t.Errorf("leftover clone temp %q in session dir", e.Name())
		}
	}
}
