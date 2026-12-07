package textbound

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
)

type failWriter struct{ err error }

func (f failWriter) Write(p []byte) (int, error) { return 0, f.err }

// TestOnceWriterErr pins the streamed-output contract: a write failure
// on the operator sink must surface via Err, not read as a clean run.
func TestOnceWriterErr(t *testing.T) {
	t.Parallel()
	want := errors.New("closed pipe")
	w := NewOnceWriter(failWriter{want})
	if _, err := w.Write([]byte("x")); !errors.Is(err, want) {
		t.Fatalf("Write err = %v, want %v", err, want)
	}
	if err := w.Err(); !errors.Is(err, want) {
		t.Fatalf("Err = %v, want %v", err, want)
	}
	// Short write with nil error still records ErrShortWrite.
	sw := NewOnceWriter(shortWriter{})
	if _, err := sw.Write([]byte("hello")); err != nil {
		t.Fatalf("short Write err = %v, want nil (sink contract)", err)
	}
	if err := sw.Err(); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Err = %v, want ErrShortWrite", err)
	}
	// Clean pass-through records nothing.
	var buf bytes.Buffer
	cw := NewOnceWriter(&buf)
	if _, err := cw.Write([]byte("ok")); err != nil || cw.Err() != nil || buf.String() != "ok" {
		t.Fatalf("clean write: err=%v recorded=%v buf=%q", err, cw.Err(), buf.String())
	}
	// Concurrent use (ssh copies stdout/stderr concurrently) is race-free.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				_, _ = cw.Write([]byte("y"))
			}
		})
	}
	wg.Wait()
}
