package cli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/vm"
)

// TestDispatchMirrorsSleepIntoRetrySeams pins the wiring: App.Sleep reaches
// the package-level seams (vm.DialSleep, backend rpcSleep via
// SetRPCSleep) that dial/RPC call sites with no App value would otherwise
// burn real backoff on, and a nil App.Sleep restores the real timers.
// dispatch is the single chokepoint every command passes through, so this
// needs no reachable machine: `version` and a usage error both enter it.
// The test reads vm.DialSleep directly: no other goroutine runs here.
func TestDispatchMirrorsSleepIntoRetrySeams(t *testing.T) {
	oldDial := vm.DialSleep
	defer func() { vm.SetDialSleep(oldDial) }()
	called := false
	app := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{},
		Sleep: func(_ context.Context, _ time.Duration) error { called = true; return nil }}
	if err := app.dispatch(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
	if vm.DialSleep == nil {
		t.Error("dispatch left DialSleep nil with App.Sleep set")
	}
	if err := vm.DialSleep(context.Background(), time.Second); err != nil {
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
	if vm.DialSleep != nil {
		t.Error("nil App.Sleep must restore real dial timer, got non-nil DialSleep")
	}
}
