package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// sessionHome lays out a session dir for a run.sh test under a fresh $HOME: $HOME/.sortie/<id>
// holds bin/gauntlet (stub), run.sh and vars (v), $HOME/work exists, and each key of files is
// written under $HOME with its parents created.
func sessionHome(t *testing.T, v Vars, stub string, files map[string][]byte) (home, dir string) {
	t.Helper()
	home = t.TempDir()
	dir = filepath.Join(home, ".sortie", v.ID)
	write := func(rel string, body []byte) {
		t.Helper()
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(".sortie", v.ID, "bin", "gauntlet"), []byte(stub))
	write(filepath.Join(".sortie", v.ID, "run.sh"), Run())
	write(filepath.Join(".sortie", v.ID, "vars"), v.Render())
	for rel, body := range files {
		write(rel, body)
	}
	if err := os.MkdirAll(filepath.Join(home, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, dir
}

// runRunScript runs dir's run.sh with HOME=home, PATH=/usr/bin:/bin and env, returning its
// combined output.
func runRunScript(t *testing.T, home, dir string, env ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(dir, "run.sh"))
	cmd.Env = append([]string{"HOME=" + home, "PATH=/usr/bin:/bin"}, env...)
	return cmd.CombinedOutput()
}
