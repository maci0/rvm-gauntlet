package cli

import (
	"strings"
	"testing"
)

// A gauntlet launch can create its deploy key and die before recording the key ID. Without a
// GitHub token rm cannot sweep keys by title, so it says which key may remain, and where.
func TestRemoveWithoutTokenNamesUnsweptDeployKey(t *testing.T) {
	f := newFixture(t)
	if err := f.run("rm", "--force", f.s.ID); err != nil {
		t.Fatalf("rm --force: %v\n%s", err, f.err)
	}
	if !strings.Contains(f.err.String(), `"sortie `+f.s.ID+`"`) || !strings.Contains(f.err.String(), "o/repo") {
		t.Errorf("stderr = %q, want a warning naming the deploy key title and repo", f.err.String())
	}
}
