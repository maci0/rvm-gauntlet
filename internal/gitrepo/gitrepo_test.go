package gitrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseGitHubRemote(t *testing.T) {
	for url, want := range map[string]string{
		"git@github.com:maci0/zos.git":           "maci0/zos",
		"git@github.com:maci0/zos":               "maci0/zos",
		"https://github.com/maci0/zos.git":       "maci0/zos",
		"https://github.com/maci0/zos/":          "maci0/zos",
		"ssh://git@github.com/maci0/my.repo.git": "maci0/my.repo",
		"https://gitlab.com/maci0/zos.git":       "",
		"/srv/git/zos.git":                       "",
		"git@github.com:maci0/zos.git/extra":     "",
		"https://github.com/maci0":               "",
	} {
		got, ok := ParseGitHubRemote(url)
		if got != want || ok != (want != "") {
			t.Errorf("ParseGitHubRemote(%q) = %q, %v; want %q", url, got, ok, want)
		}
	}
}

func TestGitPreservesEdgeSpaces(t *testing.T) {
	if testing.Short() {
		t.Skip("needs git")
	}
	// A repo dir with a leading space, and a branch that is a single NBSP plus a name
	// (legal per check-ref-format: only ASCII space is banned), must survive Git()
	// verbatim except for git's trailing newline. TrimSpace used to eat both.
	base := t.TempDir()
	dir := filepath.Join(base, " leading repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@e.c"}, {"config", "user.name", "t"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "init"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	top, err := Git("-C", dir, "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatal(err)
	}
	// EvalSymlinks: /tmp may be a symlink on some systems; compare cleaned forms.
	wantTop, _ := filepath.EvalSymlinks(dir)
	if top != wantTop && top != dir {
		t.Errorf("Top preserved = %q, want %q", top, wantTop)
	}
	branch := "\u00a0lead"
	c := exec.Command("git", "-C", dir, "checkout", "-q", "-b", branch)
	if out, err := c.CombinedOutput(); err != nil {
		t.Skipf("branch %q not creatable here: %v\n%s", branch, err, out)
	}
	got, err := Git("-C", dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if got != branch {
		t.Errorf("branch = %q, want %q (NBSP must not be trimmed)", got, branch)
	}
}
