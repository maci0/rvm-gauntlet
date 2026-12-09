package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPullRerunSameWip: pulling the same uncommitted work twice must leave
// the same wip commit, not mint a second one. commit-tree is deterministic
// for the same tree+parent+message+author ident only if the ident is
// fixed; git defaults the committer date to now, so an unchanged rerun
// used to create a fresh commit each time — the ref moved under the user,
// and rm's "already pulled" object check then had to chase a moving hash.
// A fixed committer date (like the author date commit-tree already takes
// from the environment when the caller pins it) makes the rerun converge.
func TestPullRerunSameWip(t *testing.T) {
	f := newFixture(t)
	repo := filepath.Join(f.remoteD, "repo")
	if err := os.WriteFile(filepath.Join(repo, "new.md"), []byte("fixed docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("first pull: %v", err)
	}
	first := git(t, f.local, "rev-parse", "sortie-"+f.s.ID+"/wip")
	// Cross a second boundary: git idents are second-resolution, so without
	// this the test would pass by clock luck even if each run minted anew.
	time.Sleep(1100 * time.Millisecond)
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("second pull: %v", err)
	}
	second := git(t, f.local, "rev-parse", "sortie-"+f.s.ID+"/wip")
	if first != second {
		t.Errorf("wip moved across an unchanged rerun: %s -> %s", first, second)
	}
	if got := git(t, f.local, "show", "sortie-"+f.s.ID+"/wip:new.md"); got != "fixed docs" {
		t.Errorf("wip new.md = %q", got)
	}
	// And the ref still names the pulled tree: rm accepts it as saved work.
	if !strings.Contains(git(t, f.local, "cat-file", "-p", second), "uncommitted work on the machine") {
		t.Errorf("wip commit lost its message:\n%s", git(t, f.local, "cat-file", "-p", second))
	}
}

// A ref the machine no longer has must leave the local namespace on the
// next pull: committed wip is no longer "uncommitted work on the machine",
// and a machine reset to the base has nothing left to salvage.
func TestPullDropsRefsGoneFromMachine(t *testing.T) {
	f := newFixture(t)
	repo := filepath.Join(f.remoteD, "repo")
	if err := os.WriteFile(filepath.Join(repo, "new.md"), []byte("fixed docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("first pull: %v", err)
	}
	ns := "refs/remotes/sortie-" + f.s.ID
	git(t, repo, "add", "new.md")
	git(t, repo, "-c", "user.name=t", "-c", "user.email=t@e.c", "commit", "-qm", "docs")
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("pull after commit: %v", err)
	}
	if refs := git(t, f.local, "for-each-ref", "--format=%(refname)", ns); strings.Contains(refs, "/wip") {
		t.Errorf("wip ref survived the commit on the machine: %s", refs)
	}
	git(t, repo, "reset", "-q", "--hard", f.s.Base)
	if err := f.run("pull", f.s.ID); err != nil {
		t.Fatalf("pull after reset: %v", err)
	}
	if refs := git(t, f.local, "for-each-ref", "--format=%(refname)", ns); refs != "" {
		t.Errorf("refs survived a machine with nothing new: %s", refs)
	}
}
