package cli

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"testing"
)

// TestConcurrentErrWriter: ssh copies stdout/stderr from separate
// goroutines onto one sink, and resumeWhile writes Err from its loop
// goroutine while streamCmd copies. errWriter/writeErrLocked must
// serialize a non-goroutine-safe sink (bytes.Buffer) so neither path
// corrupts it under -race.
func TestConcurrentErrWriter(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	a := &App{Out: &bytes.Buffer{}, Err: &buf}
	w := a.errWriter()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 100 {
				_, _ = fmt.Fprintf(w, "x%d-%d\n", i, j)
				a.writeErrLocked(fmt.Sprintf("y%d-%d\n", i, j))
			}
		})
	}
	wg.Wait()
	// 800 x-lines + 800 y-lines, each 1+digit+1+digits+LF: i,j<10 mostly,
	// so lengths vary — assert line count, not bytes.
	if n := bytes.Count(buf.Bytes(), []byte("\n")); n != 1600 {
		t.Errorf("lines = %d, want 1600 intact lines", n)
	}
}

// TestConcurrentReconnectNotice: attach/ssh run resumeWhile (its loop
// goroutine writes Err under writeMu) beside vm.Attach, whose
// reconnecting callback fired unlocked — racing a non-goroutine-safe
// sink and interleaving notices. reconnecting/step must take the same
// lock under -race.
func TestConcurrentReconnectNotice(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	a := &App{Out: &bytes.Buffer{}, Err: &buf}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			a.writeErrLocked("==> agent resumed\n")
		}
	})
	wg.Go(func() {
		for range 100 {
			a.reconnecting(errors.New("lost"))
			a.step("connecting %s", "x")
		}
	})
	wg.Wait()
	if n := bytes.Count(buf.Bytes(), []byte("reconnecting")); n != 100 {
		t.Errorf("reconnecting notices = %d, want 100 intact", n)
	}
}
