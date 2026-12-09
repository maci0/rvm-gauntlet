package remote

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestProfileK0sInputGate drives the real profile_k0s.sh with an empty PATH, so a gate that
// let a run through would fail at its first external command instead of reaching the network.
// A missing or malformed input must exit 2 with its message and create nothing in $HOME or
// the session dir.
func TestProfileK0sInputGate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test needs a POSIX shell")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	script, err := filepath.Abs("profile_k0s.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		env  []string
		want string
	}{
		{"token unset", nil, "k0s profile: set K0S_TOKEN in the env file"},
		{"token empty", []string{"K0S_TOKEN="}, "k0s profile: set K0S_TOKEN in the env file"},
		{"node ip with flag", []string{"K0S_TOKEN=t", "NODE_IP=10.0.0.1 --v=9"}, "k0s profile: NODE_IP must be an IP address"},
		{"node name with flag", []string{"K0S_TOKEN=t", "NODE_NAME=w1 --v=9"}, "k0s profile: NODE_NAME must be a lowercase DNS name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, d, emptyPath := t.TempDir(), t.TempDir(), t.TempDir()
			cmd := exec.Command(bash, script, "--debug")
			cmd.Dir = d
			cmd.Env = append([]string{"HOME=" + home, "PATH=" + emptyPath}, tc.env...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
				t.Fatalf("exit = %v, want status 2; stderr: %s", err, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", stderr.String(), tc.want)
			}
			for _, dir := range []string{home, d} {
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != 0 {
					t.Errorf("%s has %d entries after a refused run, want none", dir, len(entries))
				}
			}
		})
	}
}
