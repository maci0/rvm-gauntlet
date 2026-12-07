package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResolveAllCorruptIsNotEmptyStore: when every session file is
// corrupt, Resolve must name the corrupt files (List's error), not
// collapse to "no sessions" — that lie sends the operator to start a
// new run while a live machine and deploy key sit behind the file.
func TestResolveAllCorruptIsNotEmptyStore(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(st.Dir, "1207-150000.json"), []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Both shapes (repo-scoped and sole-session fallback) must surface
	// the corrupt file, never the empty-store message.
	for _, repo := range []string{"/tmp/some-repo", ""} {
		_, err := st.Resolve("", repo)
		if err == nil || strings.Contains(err.Error(), "no sessions") || !strings.Contains(err.Error(), "1207-150000") {
			t.Fatalf("Resolve(repo=%q) = %v, want the corrupt session named", repo, err)
		}
	}
	// A genuinely empty store still says "no sessions".
	if _, err := (Store{Dir: t.TempDir()}).Resolve("", "/tmp/some-repo"); err == nil || !strings.Contains(err.Error(), "no sessions") {
		t.Fatalf("empty-store Resolve = %v, want the no-sessions message", err)
	}
}
