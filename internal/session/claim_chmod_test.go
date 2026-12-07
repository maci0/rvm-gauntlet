package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestClaimTightensStateDir: THREAT_MODEL states the state dir is chmodded
// 0700 on every save. Claim is a save-class write (O_EXCL create) and must
// tighten a pre-existing wider dir like save() does, not leave session
// files world-readable-traversable.
func TestClaimTightensStateDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	st := Store{Dir: dir}
	s := &Session{ID: "20261207-150405", Backend: "ssh", Created: time.Now()}
	if err := st.Claim(s); err != nil {
		t.Fatalf("Claim: %v", err)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("after Claim dir mode = %o, want 0700", fi.Mode().Perm())
	}
	fi2, err := os.Stat(filepath.Join(dir, s.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if fi2.Mode().Perm() != 0o600 {
		t.Errorf("claim file mode = %o, want 0600", fi2.Mode().Perm())
	}
}
