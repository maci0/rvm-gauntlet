package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestConcurrentPull: two pulls of the same session racing (double-click,
// retried script) must both succeed and leave the same wip state. Before the
// unique scratch index, both shared ~/.sortie/ID/wip-index: one's rm/cp/add
// interleaved with the other's, corrupting the tree or failing spuriously.
// Each pull gets its own App (own Out/Err), as two processes would: App is
// single-goroutine by design (one Main), so sharing its buffers here would
// race the test harness, not the product path under test.
func TestConcurrentPull(t *testing.T) {
	f := newFixture(t)
	repo := filepath.Join(f.remoteD, "repo")
	if err := os.WriteFile(filepath.Join(repo, "new.md"), []byte("fixed docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Each pull gets its own App writers: bytes.Buffer is not goroutine-safe,
	// and sharing f.app's buffers across the two pulls races under -race
	// even though the pull logic itself (unique bundle temp) is concurrent.
	// This mirrors two CLI processes, each with its own stdout/stderr.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: f.app.Store}
		wg.Go(func() { errs[i] = app.pull(context.Background(), f.s) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent pull %d: %v", i, err)
		}
	}
	if got := git(t, f.local, "show", "sortie-"+f.s.ID+"/wip:new.md"); got != "fixed docs" {
		t.Errorf("wip new.md = %q, want the pulled file", got)
	}
	// Sequential rerun converges to the same state.
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("rerun pull: %v", err)
	}
	if got := git(t, f.local, "show", "sortie-"+f.s.ID+"/wip:new.md"); got != "fixed docs" {
		t.Errorf("wip new.md after rerun = %q", got)
	}
}
