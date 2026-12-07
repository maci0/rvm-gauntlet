package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestTrustLockProductionBoundsAllowRecovery pins the rerun-convergence
// invariant: production lockTimeout must exceed staleAfter, otherwise a
// waiter's deadline fires before any lock can be observed stale and a
// crashed holder's leftover lock blocks every later launch forever.
func TestTrustLockProductionBoundsAllowRecovery(t *testing.T) {
	if lockTimeout <= staleAfter {
		t.Fatalf("production lockTimeout %s must exceed staleAfter %s (stale-break unreachable otherwise)", lockTimeout, staleAfter)
	}
}

// A lock left by a crashed holder must be recoverable by a later launch:
// the first holder dies without release(), and a rerun (acquireTrustLock)
// must converge — break the stale lock and take it — instead of timing
// out on every retry forever. Production bounds cannot both be waited
// out honestly in a unit test, so drive the wait with the virtual clock
// seam: the waiter observes one unchanged lock inode for longer than
// staleAfter, which is exactly the stale-break condition the production
// loop implements (and the production deadline now outlasts it).
func TestTrustLockRecoversCrashedHolder(t *testing.T) {
	oldTimeout, oldNow, oldSleep := lockTimeout, lockNow, lockSleep
	defer func() { lockTimeout, lockNow, lockSleep = oldTimeout, oldNow, oldSleep }()
	// Deadline generous vs the 5ms polls that advance virtual time:
	// stale-break (staleAfter of observation) fires well inside it.
	lockTimeout = time.Minute

	target := filepath.Join(t.TempDir(), "settings.json")
	if _, err := acquireTrustLock(target); err != nil {
		t.Fatal(err)
	}
	// Deliberately never release: this simulates a holder killed mid-write.

	now := time.Now()
	lockNow = func() time.Time { return now }
	lockSleep = func(d time.Duration) { now = now.Add(d) }

	l, err := acquireTrustLock(target)
	if err != nil {
		t.Fatalf("rerun acquire over crashed holder's lock: %v (stale lock must be breakable)", err)
	}
	defer l.release()
	if _, err := os.Stat(l.path); err != nil {
		t.Fatalf("recovered lock missing after acquire: %v", err)
	}
	// The recovered holder is exclusive: a third acquire under a short
	// deadline must time out, not enter alongside.
	lockTimeout = 50 * time.Millisecond
	if _, err := acquireTrustLock(target); err == nil {
		t.Fatal("third acquire entered alongside recovered holder")
	}
}
