package vm

import (
	"context"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/retry"
)

// TestDialSleepThreadsIntoRetryPolicy pins the seam: vm.DialSleep (mirrored
// from cli.App.Sleep by dispatch) reaches retry.Do's backoff, so a seeded
// run's dial retries step virtual time. An unreachable port with a 1h
// package policy completes instantly through the recording fake; a
// per-session Sleep still wins over the package one.
func TestDialSleepThreadsIntoRetryPolicy(t *testing.T) {
	oldRetry, oldSleep := DialRetry, DialSleep
	defer func() { DialRetry, DialSleep = oldRetry, oldSleep }()
	DialRetry = retry.Policy{Attempts: 2, Base: time.Hour}
	var waits []time.Duration
	DialSleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	_, s := setup(t)
	s.Addr = "127.0.0.1:1" // nothing listens: every attempt fails fast
	start := time.Now()
	if _, err := Dial(context.Background(), s); err == nil {
		t.Fatal("Dial to 127.0.0.1:1 succeeded, want refusal")
	}
	if len(waits) != 1 || waits[0] != time.Hour {
		t.Errorf("waits = %v, want [1h0m0s] through DialSleep", waits)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("dial backoff burned %v real time; DialSleep must step virtual time", d)
	}
	// Per-session Sleep wins over the package seam.
	waits = nil
	var sessWaits []time.Duration
	s.DialRetry = &retry.Policy{Attempts: 2, Base: time.Hour, Sleep: func(_ context.Context, d time.Duration) error {
		sessWaits = append(sessWaits, d)
		return nil
	}}
	if _, err := Dial(context.Background(), s); err == nil {
		t.Fatal("Dial to 127.0.0.1:1 succeeded, want refusal")
	}
	if len(sessWaits) != 1 || len(waits) != 0 {
		t.Errorf("session waits = %v, package waits = %v, want session-only", sessWaits, waits)
	}
}
