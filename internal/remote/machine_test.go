package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// machineOnly skips a test that runs a machine script on this host: machines run Linux (bash 4.4+,
// GNU tools), and stock macOS has bash 3.2 and BSD tools, so a failure there says nothing about a
// machine.
func machineOnly(t testing.TB) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skipf("machine scripts run on Linux, not %s", runtime.GOOS)
	}
}

// setupSession writes one session's setup.sh and vars under home/.sortie/id, with the dir/bin the
// script installs into, and returns a func running setup.sh with HOME=home and binDir first on PATH.
func setupSession(t *testing.T, home, binDir, id string, v Vars) (dir string, setup func() error) {
	t.Helper()
	dir = filepath.Join(home, ".sortie", id)
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	v.ID, v.Dir = id, dir
	for name, body := range map[string][]byte{"setup.sh": Setup(), "vars": v.Render()} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func() error {
		cmd := exec.Command("bash", filepath.Join(dir, "setup.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=" + binDir + ":/usr/bin:/bin"}
		_, err := cmd.CombinedOutput()
		return err
	}
}

// racing runs f in two goroutines at once and returns both results.
func racing(f func() error) [2]error {
	errs := make(chan error, 2)
	go func() { errs <- f() }()
	go func() { errs <- f() }()
	return [2]error{<-errs, <-errs}
}
