package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestResolveSameFileDir pins samePath's capability branch: when both paths
// exist, os.SameFile decides — a symlinked spelling of the repo dir (and, on
// a case-insensitive filesystem, a case variant) is the same directory and
// must resolve, while a different existing directory must not.
func TestResolveSameFileDir(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Now()
	repo := t.TempDir()
	if err := st.Save(&Session{ID: NewID(t0), Backend: "ssh", Dir: repo, Created: t0}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if s, err := st.Resolve("", link); err != nil || s.Dir != repo {
		t.Errorf("Resolve(symlink %q) = %v, %v; want dir %q", link, s, err, repo)
	}
	if _, err := st.Resolve("", t.TempDir()); err == nil {
		t.Error("Resolve matched a different existing repo")
	}
}

// A session started without a repo (a script profile on an ssh server)
// records no Dir. It must never be picked as the session of the repo the
// operator stands in: an empty path cleans to ".", the current directory.
func TestResolveSkipsSessionWithoutDir(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Now()
	if err := st.Save(&Session{ID: NewID(t0), Backend: "ssh", Profile: "shell", Created: t0}); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	t.Chdir(repo)
	if s, err := st.Resolve("", repo); err == nil {
		t.Errorf("Resolve(%q) picked session %s with no Dir", repo, s.ID)
	}
}
