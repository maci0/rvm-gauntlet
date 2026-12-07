package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A future-dated lock mtime (clock step forward, holder on a skewed
// clock, or a restored file) must not make a live lock look stale:
// the old mtime-age stale-break removed it at once and a second
// holder entered alongside. Staleness now needs staleAfter of
// monotonic observation, so the waiter must time out with the live
// holder's file untouched (this test shrinks the acquire deadline below
// staleAfter; production keeps it above, see TestTrustLockRecoversCrashedHolder).
func TestTrustLockFutureMtimeDoesNotStaleBreakLiveLock(t *testing.T) {
	// Shrink the production acquire timeout: the waiter must still time
	// out (staleAfter is 30s, far above this), but the test must not burn
	// the full timeout of wall clock on every `make test`.
	old := lockTimeout
	lockTimeout = 200 * time.Millisecond
	defer func() { lockTimeout = old }()
	target := filepath.Join(t.TempDir(), "settings.json")
	holder, err := acquireTrustLock(target)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.release()
	// Age it far past staleAfter in wall-clock terms.
	past := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(holder.path, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireTrustLock(target); err == nil {
		t.Fatal("second acquire succeeded while live holder held lock (stale-break on wall-clock age)")
	}
	if _, err := os.Stat(holder.path); err != nil {
		t.Fatalf("live holder lock removed by waiter: %v", err)
	}
}
