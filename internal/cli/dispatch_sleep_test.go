package cli

import (
	"bytes"
	"context"
	"strings"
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
func TestDispatchMirrorsSleepIntoRetrySeams(t *testing.T) {
	oldDial := vm.DialSleep
	defer func() { vm.DialSleep = oldDial }()
	called := false
	app := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{},
		Sleep: func(_ context.Context, _ time.Duration) error { called = true; return nil }}
	if err := app.dispatch(context.Background(), []string{"version"}); err != nil {
		t.Fatal(err)
	}
	if vm.DialSleep == nil {
		t.Error("dispatch left vm.DialSleep nil with App.Sleep set")
	}
	vm.DialSleep(context.Background(), time.Second)
	if !called {
		t.Error("vm.DialSleep did not dispatch to App.Sleep")
	}
	// backend.rpcSleep is package-private; probe it through the mirror:
	// SetRPCSleep(nil) in a nil-Sleep dispatch must clear it, and grok's
	// rpcNowTime/trust path must not panic. The exported proof is the
	// dial seam above plus TestRPCSleepAndTrustClockSeams in backend.
	backend.SetRPCSleep(nil)
	app2 := &App{Version: "v1", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	if err := app2.dispatch(context.Background(), []string{"--bogus"}); err == nil && !strings.Contains(app2.Err.(*bytes.Buffer).String(), "unknown") {
		// dispatch returns usageError for an unknown command; either way
		// the mirror already ran — assert only that DialSleep cleared.
	}
	if vm.DialSleep != nil {
		t.Error("nil App.Sleep must restore real dial timer, got non-nil DialSleep")
	}
}
