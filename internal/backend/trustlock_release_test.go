package backend

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// TestTrustLockReleaseKeepsSuccessor: stale-break transfer — holder A's lock
// file is removed by B's stale-break, B re-creates it, then A's release must
// not delete B's live lock.
func TestTrustLockReleaseKeepsSuccessor(t *testing.T) {
	target := filepath.Join(t.TempDir(), "settings.json")

	a, err := acquireTrustLock(target)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate B breaking A's stale lock: remove A's file, create B's.
	if err := os.Remove(a.path); err != nil {
		t.Fatal(err)
	}
	b, err := acquireTrustLock(target)
	if err != nil {
		t.Fatalf("successor acquire: %v", err)
	}
	// A releases late (its work finished after the break).
	a.release()
	if _, err := os.Stat(b.path); err != nil {
		t.Fatalf("successor lock removed by predecessor release: %v", err)
	}
	b.release()
	if _, err := os.Stat(b.path); !os.IsNotExist(err) {
		t.Fatalf("lock still present after owner release: %v", err)
	}
}

// TestTrustLockConcurrentAcquireExclusive: many racers, exactly one holder
// at a time (checked via a counter that must never exceed 1).
func TestTrustLockConcurrentAcquireExclusive(t *testing.T) {
	target := filepath.Join(t.TempDir(), "settings.json")
	var wg sync.WaitGroup
	var mu sync.Mutex
	holders := 0
	maxHolders := 0
	for range 16 {
		wg.Go(func() {
			l, err := acquireTrustLock(target)
			if err != nil {
				t.Errorf("acquire: %v", err)
				return
			}
			mu.Lock()
			holders++
			if holders > maxHolders {
				maxHolders = holders
			}
			mu.Unlock()
			mu.Lock()
			holders--
			mu.Unlock()
			l.release()
		})
	}
	wg.Wait()
	if maxHolders != 1 {
		t.Errorf("concurrent holders max = %d, want 1", maxHolders)
	}
}
