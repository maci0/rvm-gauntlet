package vm

import (
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
)

// shortSink accepts at most accept bytes per Write and then reports err,
// to exercise cappedWriter's refund path under fuzz (a failing/short
// inner writer must not strand budget).
type shortSink struct {
	accept int
	err    error
}

func (s *shortSink) Write(p []byte) (int, error) {
	if s.accept >= len(p) {
		return len(p), nil
	}
	return s.accept, s.err
}

// FuzzCappedWriterBudget fuzzes cappedWriter and byteBudget.take, the
// shared 32MiB cap on stdout+stderr copied from an untrusted remote peer
// (OutputCtx/UploadCtx). The budget is shared across the two ssh copy
// goroutines, so the cap must hold in aggregate, memory must stay bounded
// by the sink's accepted bytes, a refusing sink must refund exactly the
// bytes it did not accept, and the overflow flag must be set iff the
// budget refused bytes. Inputs are small; the sink error/accept knobs
// come from the fuzz byte so short-write and error paths are covered,
// not only the happy path.
func FuzzCappedWriterBudget(f *testing.F) {
	for _, seed := range []struct {
		in     string
		budget int64
		sink   byte
	}{
		{"hello world", 8, 255},
		{"", 0, 0},
		{"1234", 4, 255},
		{"12345", 4, 0},
		{"x", 10, 2},
		{"", 10, 0},
		{strings.Repeat("a", 64), 16, 3},
		{strings.Repeat("b", 100), 0, 255},
	} {
		f.Add([]byte(seed.in), seed.budget, seed.sink)
	}
	f.Fuzz(func(t *testing.T, in []byte, budget int64, sinkByte byte) {
		if len(in) > 4096 {
			return
		}
		// Clamp the budget to a testable range: negative exercises the
		// exhausted-budget path, huge values are capped so the harness
		// itself never allocates the peer-sized 32MiB.
		if budget > 1<<20 {
			budget = 1 << 20
		}
		capv := budget
		if capv < 0 {
			capv = 0
		}
		sinkErr := errors.New("fuzz sink error")
		var sink io.Writer
		accept := -1 // unlimited
		if sinkByte != 255 {
			accept = int(sinkByte)
			sink = &shortSink{accept: accept, err: sinkErr}
		} else {
			sink = io.Discard
		}
		var buf strings.Builder
		_ = buf
		// Wrap the sink in a counting recorder so accepted bytes are
		// observable independently of the budget accounting.
		rec := &recordingWriter{inner: sink}
		b := &byteBudget{}
		b.rem.Store(budget)
		var overflow atomic.Bool
		w := cappedWriter{w: rec, budget: b, overflow: &overflow}

		// Two writes: SSH copies in arbitrary chunk sizes, so the cap
		// boundary must hold across writes, not just within one.
		half := len(in) / 2
		n1, err1 := w.Write(in[:half])
		n2, err2 := w.Write(in[half:])

		// Returned counts are the budget-taken prefix lengths: each
		// must fit in the offered chunk and sum to at most the cap
		// plus what a refunding sink handed back (checked below via
		// the remaining budget, which must never go negative or
		// exceed the initial budget).
		if n1 < 0 || n1 > half || n2 < 0 || n2 > len(in)-half {
			t.Fatalf("cappedWriter returned %d+%d for chunks %d+%d", n1, n2, half, len(in)-half)
		}
		if rem := b.rem.Load(); rem > budget || (budget >= 0 && rem < 0) || (budget < 0 && rem != budget) {
			t.Fatalf("budget rem = %d after writes (initial %d, in %d bytes): must stay in [0, initial], or exactly initial when initial < 0 (take refuses, nothing to refund)", rem, budget, len(in))
		}
		// Accepted bytes at the sink never exceed the budget cap.
		if int64(rec.n) > capv {
			t.Fatalf("sink accepted %d bytes over cap %d (in %q)", rec.n, capv, in)
		}
		// Overflow flag iff some offered byte was refused by the budget.
		// A short sink does not set it (refusal, not budget, loses bytes);
		// the unlimited sink sets it exactly when input exceeds the cap.
		if accept < 0 {
			wantOverflow := int64(len(in)) > capv
			if overflow.Load() != wantOverflow {
				t.Fatalf("overflow=%v, want %v (in %d bytes, cap %d)", overflow.Load(), wantOverflow, len(in), capv)
			}
			// With a perfect sink and a non-negative budget (the
			// production shape: rem starts at boundedRunBytes),
			// accounting is exact: rem == initial - accepted.
			if budget >= 0 {
				if want := budget - int64(rec.n); b.rem.Load() != want {
					t.Fatalf("budget rem = %d, want initial-accepted = %d", b.rem.Load(), want)
				}
			}
			_ = err1
			_ = err2
		} else {
			// Refunding sink: rem == initial - accepted still holds
			// when the initial budget was non-negative, because the
			// refund returns exactly what the sink did not take.
			if budget >= 0 {
				if want := budget - int64(rec.n); b.rem.Load() != want {
					t.Fatalf("budget rem = %d, want initial-accepted = %d (sink accept %d, in %q)", b.rem.Load(), want, accept, in)
				}
			}
		}
		// take() alone: asking is safe at every budget and never
		// hands out more than requested or more than remains.
		b2 := &byteBudget{}
		b2.rem.Store(budget)
		// take is only ever called with len(p) >= 0 in production
		// (cappedWriter.Write); a negative ask is a caller bug whose
		// result (min(rem, ask)) is not part of the contract.
		for _, ask := range []int{0, 1, 7, len(in)} {
			got := b2.take(ask)
			if ask == 0 && got != 0 {
				t.Fatalf("take(0) = %d, want 0", got)
			}
			if got < 0 || (ask > 0 && got > ask) {
				t.Fatalf("take(%d) = %d, want in [0,%d]", ask, got, ask)
			}
			if int64(got) > budget && budget >= 0 {
				t.Fatalf("take(%d) = %d over budget %d", ask, got, budget)
			}
		}
	})
}

type recordingWriter struct {
	inner io.Writer
	n     int
}

func (r *recordingWriter) Write(p []byte) (int, error) {
	n, err := r.inner.Write(p)
	r.n += n
	return n, err
}
