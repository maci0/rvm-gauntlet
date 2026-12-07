package backend

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// TestTrustConcurrentSameFolder: two launches racing to trust the same folder
// (double-launched rvm-gauntlet) must append one section, not two. The
// read-check-append sequence needs a lock; without it both see "absent" and
// both append, leaving a duplicate TOML section the grok CLI may reject.
func TestTrustConcurrentSameFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := "/some/repo"
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { errs[i] = trustGrokFolder(dir) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent trust %d: %v", i, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), `[folders."/some/repo"]`); n != 1 {
		t.Errorf("trusted sections = %d, want 1:\n%s", n, b)
	}
	// Distinct folders racing still each land exactly once.
	errs = make([]error, 8)
	for i := range errs {
		idx := i
		wg.Go(func() { errs[idx] = trustGrokFolder("/repo/" + string(rune('a'+idx))) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent distinct trust %d: %v", i, err)
		}
	}
	b, _ = os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
	for i := range 8 {
		d := "/repo/" + string(rune('a'+i))
		if n := strings.Count(string(b), `[folders."`+d+`"]`); n != 1 {
			t.Errorf("%s sections = %d, want 1", d, n)
		}
	}
}
