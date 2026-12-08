package github

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A kill mid-download strands its .download-* temp inside the tag dir
// (the deferred Remove never runs); the next prune must reclaim it once
// stranded past StaleTempMaxAge, while a concurrent fetch's fresh
// in-flight temp and unrelated files survive.
func TestPruneReleaseCacheSweepsStrandedDownloads(t *testing.T) {
	repoDir := t.TempDir()
	for _, tag := range []string{"v1.0.0", "v1.1.0"} {
		dir := filepath.Join(repoDir, tag)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bin"), []byte("verified"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stranded := filepath.Join(repoDir, "v1.1.0", ".download-123456")
	if err := os.WriteFile(stranded, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Age it past StaleTempMaxAge: prune sweeps only stranded (old) temps,
	// never a concurrent fetch's fresh in-flight one (age-gated like every
	// other sweep; see PruneStaleTemps).
	mt := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stranded, mt, mt); err != nil {
		t.Fatal(err)
	}
	// A fresh temp is an in-flight download by another fetch: it must survive.
	live := filepath.Join(repoDir, "v1.1.0", ".download-live123")
	if err := os.WriteFile(live, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(repoDir, "v1.1.0", "keep.txt")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	pruneReleaseCache(repoDir, "v1.1.0")
	if _, err := os.Stat(stranded); !os.IsNotExist(err) {
		t.Fatalf("stranded temp survived prune: stat err = %v", err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("in-flight download temp pruned: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated file removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repoDir, "v1.1.0", "bin")); err != nil {
		t.Fatalf("kept tag binary removed: %v", err)
	}
}
