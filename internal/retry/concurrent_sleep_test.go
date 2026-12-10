package retry

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// Concurrent Do callers read the package sleep seam while another
// goroutine swaps it under sleepMu: the snapshot under sleepMu must keep
// the func-value read race-free under -race. Not parallel: it swaps the
// package sleep var.
func TestConcurrentSleepSwap(t *testing.T) {
	stop := make(chan struct{})
	var swapWg sync.WaitGroup
	swapWg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			sleepMu.Lock()
			old := sleep
			sleep = func(_ context.Context, _ time.Duration) error { return nil }
			sleepMu.Unlock()
			sleepMu.Lock()
			sleep = old
			sleepMu.Unlock()
		}
	})
	boom := errors.New("boom")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 50 {
				// Swapping the seam must not swallow the operation's
				// failure: every retry run still reports boom.
				if err := Do(context.Background(), Policy{Attempts: 2, Base: time.Millisecond}, func() error { return boom }); !errors.Is(err, boom) {
					t.Errorf("Do = %v, want the operation's boom", err)
				}
			}
		})
	}
	wg.Wait()
	close(stop)
	swapWg.Wait()
}
