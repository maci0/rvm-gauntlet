package textbound

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// TestBoundedWriterCapsGrowth pins the resource bound: a subprocess (or
// HTTP peer) that never stops writing must not grow the captured buffer
// without limit. Errors surface the overflow instead of truncating silently.
func TestBoundedWriterCapsGrowth(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	w := NewBoundedWriter(&buf, 4)
	n, err := w.Write([]byte("0123456789"))
	if err == nil {
		t.Fatal("expected overflow error")
	}
	if n != 4 {
		t.Errorf("n=%d, want 4 (bytes accepted before cap)", n)
	}
	if got := buf.String(); len(got) > 4 {
		t.Errorf("captured %d bytes, want <=4: %q", len(got), got)
	}
	// Under cap: pass-through, no error.
	var buf2 bytes.Buffer
	w2 := NewBoundedWriter(&buf2, 16)
	if n, err := w2.Write([]byte("hello")); err != nil || n != 5 || buf2.String() != "hello" {
		t.Errorf("under-cap write: n=%d err=%v buf=%q", n, err, buf2.String())
	}
	// Repeated writes past cap keep buf bounded.
	for i := 0; i < 1000; i++ {
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}
	if buf.Len() > 4 {
		t.Errorf("after repeated overflow buf=%d bytes, want <=4", buf.Len())
	}
}

// TestBoundedWriterZeroCap accepts nothing; negative treated as zero.
func TestBoundedWriterZeroCap(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	w := NewBoundedWriter(&buf, 0)
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("zero-cap writer accepted a byte")
	}
	if buf.Len() != 0 {
		t.Errorf("buf=%d, want 0", buf.Len())
	}
}

// TestBoundedWriterConcurrentWrite pins concurrent safety: x/crypto/ssh
// copies stdout/stderr from separate goroutines onto one writer, so
// concurrent Write must serialize the cap check and the inner buffer
// (a bytes.Buffer race corrupts the capture and overruns the cap).
func TestBoundedWriterConcurrentWrite(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	w := NewBoundedWriter(&buf, 4096)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				_, _ = w.Write(make([]byte, 64))
			}
		})
	}
	wg.Wait()
	if buf.Len() > 4096 {
		t.Fatalf("captured %d bytes, want <=4096", buf.Len())
	}
	if err := w.Err(); err == nil {
		t.Fatal("want overflow error after cap reached")
	}
}
