package retry

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

// A hostile or mis-clocked Retry-After hint must not park the caller past
// the policy's own bound: production policies carry Max, so the hint is
// capped there instead of at the representable-duration ceiling.
func TestDoCapsRetryAfterAtPolicyMax(t *testing.T) {
	old := sleep
	defer func() { sleep = old }()
	var waits []time.Duration
	sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	boom := errors.New("boom")

	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	huge := ParseRetryAfter(http.Header{"Retry-After": {"9223372036854775807"}}, now)
	if huge <= time.Hour {
		t.Fatalf("fixture huge = %v, want > 1h", huge)
	}
	waits = nil
	_ = Do(context.Background(), Policy{Attempts: 2, Base: time.Second, Max: 30 * time.Second}, func() error {
		return After(boom, huge)
	})
	if want := []time.Duration{30 * time.Second}; len(waits) != 1 || waits[0] != want[0] {
		t.Fatalf("waits = %v, want %v (hint capped at Max)", waits, want)
	}

	// HTTP-date far future (server clock ahead): same cap.
	far := now.Add(365 * 24 * time.Hour)
	hint := ParseRetryAfter(http.Header{"Retry-After": {far.Format(http.TimeFormat)}}, now)
	waits = nil
	_ = Do(context.Background(), Policy{Attempts: 2, Base: time.Second, Max: 30 * time.Second}, func() error {
		return After(boom, hint)
	})
	if len(waits) != 1 || waits[0] != 30*time.Second {
		t.Fatalf("date-hint waits = %v, want [30s]", waits)
	}
}
