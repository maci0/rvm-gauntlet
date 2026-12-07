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
