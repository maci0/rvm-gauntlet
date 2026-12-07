package ntfy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestWaitAddressVirtualSleep proves poll waits go through Client.Sleep: a 1h
// PollEvery with a recording fake completes instantly and records the wait.
// The timeout exceeds the virtual wait (2h > 1h): a wait past the timeout
// stops before the next poll, so this shapes the budget accordingly.
func TestWaitAddressVirtualSleep(t *testing.T) {
	t.Parallel()
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if polls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprintf(w, `{"event":"message","message":"tailcat=%s"}`, addr)
	}))
	defer srv.Close()
	var waits []time.Duration
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: time.Hour,
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	got, err := c.WaitAddress(context.Background(), "topic", 2*time.Hour, func() error { return nil })
	if err != nil || got != addr {
		t.Fatalf("WaitAddress = %q, %v", got, err)
	}
	if len(waits) != 1 || waits[0] != time.Hour {
		t.Errorf("waits = %v, want [1h0m0s]", waits)
	}
}
