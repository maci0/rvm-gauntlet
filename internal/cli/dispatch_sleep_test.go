package cli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/backend"
	"github.com/maci0/rvm-gauntlet/internal/vm"
)

// TestDispatchMirrorsSleepIntoRetrySeams pins the wiring: App.Sleep reaches
// the package-level seams (vm.DialSleep, backend rpcSleep via
// SetRPCSleep) that dial/RPC call sites with no App value would otherwise
// burn real backoff on, and a nil App.Sleep restores the real timers.
// dispatch is the single chokepoint every command passes through, so this
// needs no reachable machine: `version` and a usage error both enter it.
// The seam is read via DialSleepFn (the locked reader), never the var
// directly: dispatch's write is mutex-guarded against keepalive reads
// on other goroutines.
func TestDispatchMirrorsSleepIntoRetrySeams(t *testing.T) {
	oldDial := vm.DialSleep
	defer func() { vm.SetDialSleep(oldDial) }()
	called := false
	app := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{},
		Sleep: func(_ context.Context, _ time.Duration) error { called = true; return nil }}
	if err := app.dispatch(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
	if vm.DialSleepFn() == nil {
		t.Error("dispatch left DialSleep nil with App.Sleep set")
	}
	if err := vm.DialSleepFn()(context.Background(), time.Second); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("vm.DialSleep did not dispatch to App.Sleep")
	}
	// backend.rpcSleep has no exported reader, so its clearing proof
	// lives in TestRPCSleepAndTrustClockSeams (backend); the dial seam
	// above is the exported proof for this dispatch path. No manual
	// SetRPCSleep(nil) here: that would prove the setter, not dispatch.
	app2 := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	// --bogus is an unknown command/flag: dispatch returns its usageError
	// before the mirror's clearing would be observable through output, so
	// assert the error itself and then the cleared seam. (Previously the
	// error was swallowed by a guard that could never fail.)
	derr := app2.dispatch(context.Background(), []string{"--bogus"})
	if derr == nil {
		t.Error("dispatch(--bogus) succeeded, want usage error")
	}
	if vm.DialSleepFn() != nil {
		t.Error("nil App.Sleep must restore real dial timer, got non-nil DialSleep")
	}
}

// TestDispatchMirrorsNowIntoRPCClock pins App.Now reaching backend's
// rpcNow (grok HTTP-date Retry-After and decided_at stamps on the
// Status/Release paths that carry no Env), read back through RPCNowFn
// (the locked reader, like vm.DialSleepFn): deleting the SetRPCNow
// mirror in dispatch must fail here, not pass. A nil App.Now must then
// restore the real wall clock — the seam reads back nil (rpcNowTime
// falls back to time.Now), never the stale fixed instant.
func TestDispatchMirrorsNowIntoRPCClock(t *testing.T) {
	defer backend.SetRPCNow(nil)
	fixed := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return fixed }
	app := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Now: nowFn}
	if err := app.dispatch(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
	if got := backend.RPCNowFn(); got == nil {
		t.Fatal("dispatch left rpcNow nil with App.Now set (mirror missing)")
	} else if !got().Equal(fixed) {
		t.Errorf("rpcNow() = %v, want App.Now instant %v", got(), fixed)
	}
	app2 := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	if err := app2.dispatch(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
	if backend.RPCNowFn() != nil {
		t.Error("nil App.Now must restore real clock (nil rpcNow), got a stale seam")
	}
}
