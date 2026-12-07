package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A waiter must not stale-break a successor whose lock file happens to
// reuse the predecessor's (dev,ino) — inode numbers are recycled by the
// filesystem after unlink, so identity alone cannot tell a fresh holder
// from the crashed one the waiter has been observing. Staleness needs
// observation of the same file version: include mtime+size in the
// observed token so a re-created file resets the window.
func TestTrustLockWaiterDoesNotBreakReusedInodeSuccessor(t *testing.T) {
	oldTimeout, oldNow, oldSleep := lockTimeout, lockNow, lockSleep
	defer func() { lockTimeout, lockNow, lockSleep = oldTimeout, oldNow, oldSleep }()
	// Deadline must expire before the successor accumulates its own
	// staleAfter of observation: swap lands staleAfter-10ms in, so only
	// predecessor-credited time (the bug) can break it inside 40s; a
	// correct waiter times out with the successor untouched.
	lockTimeout = staleAfter + 10*time.Second

	target := filepath.Join(t.TempDir(), "settings.json")
	crashed, err := acquireTrustLock(target)
	if err != nil {
		t.Fatal(err)
	}
	// Crashed holder: file stays, review-loop never released.

	var successor *trustLock
	var swapped bool
	now0 := time.Now()
	now := now0
	lockNow = func() time.Time { return now }
	lockSleep = func(d time.Duration) {
		now = now.Add(d)
		if !swapped && now.Sub(now0) >= staleAfter-10*time.Millisecond {
			// Predecessor file vanishes (its holder's release ran) and a
			// live successor creates a fresh lock file at the same path
			// just before the waiter's stale threshold fires.
			if err := os.Remove(crashed.path); err != nil {
				t.Error(err)
				return
			}
			s, err := acquireTrustLock(target)
			if err != nil {
				t.Error(err)
				return
			}
			successor = s
			swapped = true
		}
	}

	_, err = acquireTrustLock(target)
	if err == nil {
		if successor != nil {
			successor.release()
		}
		t.Fatal("waiter acquired over live successor (stale-break on recycled identity)")
	}
	if successor == nil {
		t.Fatal("successor never created during waiter poll")
	}
	defer successor.release()
	if _, err := os.Stat(successor.path); err != nil {
		t.Fatalf("live successor lock broken by waiter: %v", err)
	}
	if successor.f != nil {
		if _, err := successor.f.Stat(); err != nil {
			t.Fatalf("successor lock file removed by waiter: %v", err)
		}
	}
	_ = crashed
}
