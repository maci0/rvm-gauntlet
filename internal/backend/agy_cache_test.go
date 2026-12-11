package backend

import (
	"os"
	"path/filepath"
	"testing"
)

// agyCacheDir points XDG_CACHE_HOME at a temp dir with agy's log dir under it, and returns it.
func agyCacheDir(t *testing.T) string {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(cache, "sortie", "agy"), 0o700); err != nil {
		t.Fatal(err)
	}
	return cache
}
