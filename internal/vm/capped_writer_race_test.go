package vm

import (
	"context"
	"io"
	"sync"
	"testing"
)

// TestOutputConcurrentStreamsSharedBudget: x/crypto/ssh copies stdout and
// stderr from separate goroutines; both writers share one budget. Under
// -race the shared counter must not race, and the cap must hold across
// streams (not per-stream).
func TestOutputConcurrentStreamsSharedBudget(t *testing.T) {
	_, s := setup(t)
	v, err := Dial(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	// Flood both streams past the 32MiB combined cap check would be slow;
	// use many concurrent runs to maximise overlap of the two copy goroutines.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			_, _ = v.OutputCtx(context.Background(),
				`python3 -c "import sys; sys.stdout.write('x'*300000); sys.stdout.flush(); sys.stderr.write('y'*300000); sys.stderr.flush()"`)
		})
	}
	wg.Wait()
}

func TestCappedWriterSharedBudgetCap(t *testing.T) {
	budget := &byteBudget{}
	budget.rem.Store(10)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var total int
	for range 16 {
		wg.Go(func() {
			n, _ := cappedWriter{w: io.Discard, budget: budget}.Write([]byte("12345"))
			mu.Lock()
			total += n
			mu.Unlock()
		})
	}
	wg.Wait()
	if total > 10 {
		t.Errorf("shared budget overrun: %d bytes accepted, cap 10", total)
	}
	if total != 10 {
		t.Errorf("accepted = %d, want cap 10 fully used", total)
	}
	if budget.rem.Load() != 0 {
		t.Errorf("budget rem = %d, want 0 (cap exhausted)", budget.rem.Load())
	}
}
