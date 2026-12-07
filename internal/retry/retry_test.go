package retry

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

var fast = Policy{Attempts: 3, Base: time.Millisecond, Max: time.Millisecond}

func TestDo(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	calls := 0
	if err := Do(context.Background(), fast, func() error { calls++; return boom }); !errors.Is(err, boom) || calls != 3 {
		t.Errorf("transient: err %v after %d calls, want boom after 3", err, calls)
	}
	calls = 0
	if err := Do(context.Background(), fast, func() error { calls++; return Permanent(boom) }); err != boom || calls != 1 {
		t.Errorf("permanent: err %v after %d calls, want unwrapped boom after 1", err, calls)
	}
	calls = 0
	if err := Do(context.Background(), fast, func() error { calls++; return fmt.Errorf("wrap: %w", Permanent(boom)) }); err != boom || calls != 1 {
		t.Errorf("wrapped permanent: err %v after %d calls, want unwrapped boom after 1 (no wrap text)", err, calls)
	}
	calls = 0
	err := Do(context.Background(), fast, func() error {
		if calls++; calls < 2 {
			return boom
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Errorf("recovering: err %v after %d calls", err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	slow := Policy{Attempts: 3, Base: time.Hour, Max: time.Hour}
	if err := Do(ctx, slow, func() error { calls++; return boom }); !errors.Is(err, context.Canceled) || !errors.Is(err, boom) || calls != 1 {
		t.Errorf("cancelled: err %v after %d calls, want joined boom+context.Canceled after 1", err, calls)
	}
	calls = 0
	if err := Do(context.Background(), Policy{Attempts: 0, Base: time.Millisecond, Max: time.Millisecond}, func() error { calls++; return boom }); !errors.Is(err, boom) || calls != 1 {
		t.Errorf("zero attempts: err %v after %d calls, want boom after 1 (at least one try)", err, calls)
	}
	calls = 0
	start := time.Now()
	if err := Do(context.Background(), Policy{Attempts: 0, Base: time.Hour, Max: time.Hour}, func() error { calls++; return boom }); !errors.Is(err, boom) || calls != 1 || time.Since(start) > time.Second {
		t.Errorf("zero attempts: err %v after %d calls in %s, want one immediate call", err, calls, time.Since(start))
	}
}
