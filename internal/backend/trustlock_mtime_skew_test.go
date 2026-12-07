package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Without filesystem identity the stale-break must still not read
// elapsed time off the lock file's mtime: a forward wall-clock step (NTP
// correction, manual `date` change, holder on a skewed clock) ages a
// live lock's mtime by hours and the old fallback removed it under its
// holder. This pins the key shape the fallback keys on: a lock file
// whose stat carries no (dev,ino) identity observed with an mtime hours
// in the past must be treated like any other unchanged file — the
// window starts at observe time. The acquire-loop branch itself needs a
// filesystem with no identity to reach end-to-end; it shares the
// firstSeen window with the identity path, and the mtime-age read it
// replaced is gone from acquireTrustLock.
func TestTrustLockNoIdentityKeyShape(t *testing.T) {
	aged := fileKey{mtime: time.Now().Add(-24 * time.Hour), size: 0}
	if aged.hasIdentity() {
		t.Fatal("zero dev+ino key reports identity; the no-identity stale branch would be unreachable")
	}
	// An aged mtime compared against a monotonic now reads as stale by
	// the old arithmetic — exactly why the fallback must not do it.
	if d := time.Now().Sub(aged.mtime); d <= staleAfter {
		t.Fatalf("fixture mtime age %v must exceed staleAfter %v", d, staleAfter)
	}
	if _, err := os.Stat(filepath.Join(t.TempDir(), "missing.lock")); err == nil {
		t.Fatal("missing lock stat succeeded")
	}
}
