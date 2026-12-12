//go:build !windows

package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGitRefPostCmd runs the post command GitRefRendezvous puts in the bootstrap against a local
// bare repo standing in for github.com (a url.insteadOf rewrite, as the provider's git config does
// with its token). The ref must hold one commit whose message carries the address, a rerun must
// replace it (force push), and a malformed repo must be refused before any shell is built.
func TestGitRefPostCmd(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	bare := filepath.Join(t.TempDir(), "r.git")
	if out, err := exec.Command(git, "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if _, err := (GitRefRendezvous{Repo: "o/../r"}).postCmd("sortie-abc", "x"); err == nil {
		t.Fatal("malformed repo accepted")
	}
	post, err := GitRefRendezvous{Repo: "o/r"}.postCmd("sortie-abc", `$(tc_addr "$tc_dir")`)
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"tcFIRSTaddressAAAAAAAAAAAAA", "tcSECONDaddressBBBBBBBBBBBB"} {
		cmd := exec.Command(bash, "-c", `tc_dir=unused; tc_addr() { echo "$ADDR"; }; `+post)
		cmd.Env = append(os.Environ(), "ADDR="+addr, "HOME="+t.TempDir(), "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url.file://"+bare+".insteadOf", "GIT_CONFIG_VALUE_0=https://github.com/o/r")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("post %s: %v %s", addr, err, out)
		}
		out, err := exec.Command(git, "--git-dir", bare, "log", "--format=%B", "refs/sortie/sortie-abc").Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != "tailcat="+addr {
			t.Errorf("ref history = %q, want one commit with tailcat=%s", got, addr)
		}
	}
}
