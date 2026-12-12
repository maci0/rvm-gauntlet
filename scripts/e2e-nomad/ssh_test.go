//go:build linux && amd64

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/sshtest"
)

func TestSecureSSHWorker(t *testing.T) {
	sortie, archive := os.Getenv("SORTIE_NOMAD_E2E_BINARY"), os.Getenv("SORTIE_NOMAD_E2E_ZIP")
	if sortie == "" || archive == "" {
		t.Skip("set SORTIE_NOMAD_E2E_BINARY and SORTIE_NOMAD_E2E_ZIP to run the live integration")
	}
	if os.Geteuid() == 0 {
		t.Fatal("run as a regular user")
	}
	for _, path := range []string{sortie, archive} {
		if !filepath.IsAbs(path) {
			t.Fatal("use absolute binary and archive paths")
		}
	}
	root, err := os.MkdirTemp("/tmp", "sortie-nomad-ssh-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	client, guest, bin := filepath.Join(root, "client"), filepath.Join(root, "guest"), filepath.Join(root, "bin")
	for _, dir := range []string{client, guest, bin} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(root, "tmux")
	t.Cleanup(func() {
		cmd := exec.Command(tmux, "-S", socket, "kill-server")
		cmd.Env = []string{"HOME=" + guest, "PATH=/usr/bin:/bin"}
		_ = cmd.Run()
	})
	shim := "#!/bin/sh\nexec " + remote.Quote(tmux) + " -f /dev/null -S " + remote.Quote(socket) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(shim), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	ssh := sshtest.Start(t, client, guest)
	cmd := exec.CommandContext(t.Context(), "python3", "-B", "secure.py", root, sortie, archive, "fixture@"+ssh.Addr)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + client, "LC_ALL=C"}
	out, err := cmd.CombinedOutput()
	t.Log(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
}
