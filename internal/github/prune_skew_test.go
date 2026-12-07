package github

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A restore/clock-step can give the newest version an old mtime and a
// stale one a future mtime; prune must keep by version, not mtime, or
// it deletes the release being kept and retains the stale one.
func TestPruneReleaseCacheSkewedMtimesKeepsNewestVersion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	old := time.Unix(1_600_000_000, 0)
	future := time.Unix(1_900_000_000, 0)
	for tag, mt := range map[string]time.Time{"v3.0.0": old, "v2.0.0": future, "v1.0.0": future, "v0.9.0": future} {
		dir := filepath.Join(root, tag)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bin"), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	pruneReleaseCache(root, "v3.0.0")
	for _, gone := range []string{"v1.0.0", "v0.9.0"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still present (err=%v), want pruned", gone, err)
		}
	}
	for _, kept := range []string{"v3.0.0", "v2.0.0"} {
		if _, err := os.Stat(filepath.Join(root, kept)); err != nil {
			t.Errorf("%s pruned, want kept: %v", kept, err)
		}
	}
}
