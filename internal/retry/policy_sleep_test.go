package retry

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// TestDoPolicySleep proves Policy.Sleep wins over the package sleep var: a
// per-operation seam steps virtual time even while the process-wide var
// would burn real seconds. This is the seam github/vm/grok thread
// cli.App.Sleep through, so a seeded run replays by attempt count.
func TestDoPolicySleep(t *testing.T) {
	old := sleep
	defer func() { sleep = old }()
	var pkgWaits []time.Duration
	sleep = func(_ context.Context, d time.Duration) error { pkgWaits = append(pkgWaits, d); return nil }
	var waits []time.Duration
	boom := errors.New("boom")
	calls := 0
	p := Policy{Attempts: 3, Base: time.Hour, Sleep: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}
	if err := Do(context.Background(), p, func() error { calls++; return boom }); !errors.Is(err, boom) || calls != 3 {
		t.Fatalf("err %v after %d calls, want boom after 3", err, calls)
	}
	if want := []time.Duration{time.Hour, 2 * time.Hour}; !reflect.DeepEqual(waits, want) {
		t.Errorf("policy waits = %v, want virtual %v", waits, want)
	}
	if len(pkgWaits) != 0 {
		t.Errorf("package sleep waits = %v, want none (policy seam must win)", pkgWaits)
	}
	// Zero wait still goes through Policy.Sleep (d<=0 is the real timer's
	// shortcut, not the injected seam's): a simulator counting steps sees it.
	waits = nil
	_ = Do(context.Background(), Policy{Attempts: 2, Sleep: func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}}, func() error { return boom })
	if len(waits) != 1 || waits[0] != 0 {
		t.Errorf("zero-base waits = %v, want [0s] through the seam", waits)
	}
}
