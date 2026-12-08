package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestSyncFetchedRefs pins the pull durability half docs/recovery.md
// claims: after a fetch, syncFetchedRefs finds and syncs the pack and ref
// files git just wrote (a missing pack dir or ref namespace is a skip, not
// an error), so a power loss cannot roll an acked pull back while rm has
// already wiped the machine copy. The fsync itself is unobservable without
// a crash; what this pins is the walk: an empty .git yields no error (the
// missing-path skip) and a populated one yields none either.
func TestSyncFetchedRefs(t *testing.T) {
	empty := t.TempDir()
	if err := syncFetchedRefs(empty, "refs/remotes/rvm-1"); err != nil {
		t.Errorf("syncFetchedRefs(empty gitdir) = %v, want nil (missing paths skip)", err)
	}
	// Populated by a real pull fixture.
	f := newFixture(t)
	gitDir := filepath.Join(f.local, ".git")
	ns := "refs/remotes/rvm-" + f.s.ID
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("pull: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gitDir, filepath.FromSlash(ns), "main")); err != nil {
		t.Fatalf("pulled ref file missing (walk would skip it): %v", err)
	}
	if err := syncFetchedRefs(gitDir, ns); err != nil {
		t.Errorf("syncFetchedRefs(populated) = %v, want nil", err)
	}
	if err := syncFetchedRefs(filepath.Join(t.TempDir(), "nope"), ns); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("syncFetchedRefs(nonexistent gitdir) = %v, want nil-or-NotExist skip", err)
	}
}
