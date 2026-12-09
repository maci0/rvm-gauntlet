package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLaunchImage runs launch.sh's run mode with IMAGE set and a stub docker: the profile runs
// through docker run with the env file and session dir, its arguments intact, and the container's
// exit status is recorded.
func TestLaunchImage(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id1")
	bin := filepath.Join(home, "bin")
	for _, p := range []string{d, bin} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	docker := "#!/bin/sh\n[ \"$1\" = info ] && exit 0\nprintf '%s\\n' \"$@\" > \"$HOME/docker-args\"\nexit 5\n"
	vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Image: "ghcr.io/o/img:1", Args: []string{"a b", "$(touch pwned)"}}
	for name, body := range map[string]string{
		"launch.sh": string(Launch()), "vars": string(vars.Render()), "profile": "#!/bin/sh\nexit 0\n", "env": "K=v\n",
	} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(d, "launch.sh"), "run")
	cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin", "SHELL=/bin/true"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("launch.sh run: %v\n%s", err, out)
	}
	args, err := os.ReadFile(filepath.Join(home, "docker-args"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{"run", "--rm", "--name", "sortie-id1", "--privileged", "--network", "host",
		"-v", d + ":" + d, "-w", d, "--env-file", d + "/env", "ghcr.io/o/img:1", d + "/profile", "a b", "$(touch pwned)"}, "\n") + "\n"
	if string(args) != want {
		t.Errorf("docker args:\n%s\nwant:\n%s", args, want)
	}
	if b, err := os.ReadFile(filepath.Join(d, "exit-code")); err != nil || string(b) != "5\n" {
		t.Errorf("exit-code %q, %v", b, err)
	}
}
