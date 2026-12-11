package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupCloneRaceConverges: two setup.sh runs racing before either has
// a checkout must both exit 0 leaving one whole checkout. A plain clone
// into $WORKDIR fails the loser with "destination already exists", and
// launch rollback then wipes the winner's checkout; cloning into a
// per-process temp and renaming into place converges. The git stub does a
// real clone (local path) with a delay to widen the race window.
func TestSetupCloneRaceConverges(t *testing.T) {
	machineOnly(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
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
	stub := "#!/bin/bash\n" +
		"if [ \"$1\" = clone ]; then sleep 0.3; exec " + realGit + " clone -q --branch main " + src + " \"${@: -1}\"; fi\n" +
		"if [ \"$1\" = remote ]; then echo \"https://github.com/o/r.git\"; exit 0; fi\n" +
		"exit 0\n"
	for name, body := range map[string]string{
		"git": stub, "tmux": "#!/bin/bash\nif [ \"$1\" = has-session ]; then exit 1; fi\nexit 0\n",
		"curl": "#!/bin/bash\nexit 0\n", "sha256sum": "#!/bin/bash\nexit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d, setup := setupSession(t, home, bin, "id9", Vars{Repo: "o/r", Branch: "main",
		Workdir: "~/.sortie/id9/r"})
	work := filepath.Join(d, "r")
	for _, err := range racing(setup) {
		if err != nil {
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
