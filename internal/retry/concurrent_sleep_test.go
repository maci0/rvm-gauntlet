package retry

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// Timeout: do NOT parallel

// Concurrent Do callers read the package sleep seam while another
// goroutine swaps it: snapshot under sleepMu must keep the func-value
// read race-free under -race. Swapper uses SetSleepForTest (the locked
// setter); same-package tests assigning sleep directly would bypass it.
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
			restore := SetSleepForTest(func(_ context.Context, _ time.Duration) error { return nil })
			restore()
		}
	})
	boom := errors.New("boom")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 50 {
				_ = Do(context.Background(), Policy{Attempts: 2, Base: time.Millisecond}, func() error { return boom })
			}
		})
	}
	wg.Wait()
	close(stop)
	swapWg.Wait()
}
