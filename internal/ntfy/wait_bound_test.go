package ntfy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A Sleep seam that returns nil past the deadline (virtual time stepping
// past `timeout`) must not spin polls forever: ctx bounds the wait even
// when the injected sleep reports success.
func TestWaitAddressVirtualSleepPastTimeoutReturns(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: time.Millisecond,
		Sleep: func(ctx context.Context, d time.Duration) error {
			// Simulate a virtual clock jumping past the deadline while
			// reporting a successful wait.
			<-ctx.Done()
			return nil
		}}
	_, err := c.WaitAddress(context.Background(), "t", 20*time.Millisecond, func() error { return nil })
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("err = %v, want timeout naming last poll error 429", err)
	}
}
