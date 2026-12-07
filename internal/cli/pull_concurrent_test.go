package cli

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestConcurrentPull: two pulls of the same session racing (double-click,
// retried script) must both succeed and leave the same wip state. Before the
// unique scratch index, both shared ~/.rvm/ID/wip-index: one's rm/cp/add
// interleaved with the other's, corrupting the tree or failing spuriously.
func TestConcurrentPull(t *testing.T) {
	f := newFixture(t)
	repo := filepath.Join(f.remoteD, "repo")
	if err := os.WriteFile(filepath.Join(repo, "new.md"), []byte("fixed docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = f.app.pull(context.Background(), f.s) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent pull %d: %v", i, err)
		}
	}
	if got := git(t, f.local, "show", "rvm-"+f.s.ID+"/wip:new.md"); got != "fixed docs" {
		t.Errorf("wip new.md = %q, want the pulled file", got)
	}
	// Sequential rerun converges to the same state.
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("rerun pull: %v", err)
	}
	if got := git(t, f.local, "show", "rvm-"+f.s.ID+"/wip:new.md"); got != "fixed docs" {
		t.Errorf("wip new.md after rerun = %q", got)
	}
}
