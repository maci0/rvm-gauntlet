package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A 429 carrying Retry-After must space the retry by at least that hint
// (capped by the Network policy), not by the fixed 2s backoff: the server
// said when it will accept the next call, and re-hitting early just earns
// another 429. attempts pins the count so the test stays fast; the policy
// Max (30s) caps the 1s hint wait either way.
func TestAPIHonorsRetryAfter(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"message":"slow down"}`)
			return
		}
		fmt.Fprint(w, `{"tag_name":"v1"}`)
	}))
	defer srv.Close()
	c := testClient(t, srv.Config.Handler)
	c.attempts = 2
	start := time.Now()
	tag, err := c.LatestTag(context.Background(), "o/r")
	if err != nil || tag != "v1" {
		t.Fatalf("LatestTag = %q, %v; want v1 after one 429", tag, err)
	}
	if hits.Load() != 2 {
		t.Errorf("hits = %d, want 2 (429 then 200)", hits.Load())
	}
	if d := time.Since(start); d < time.Second {
		t.Errorf("retry waited %v, want at least the 1s Retry-After hint", d)
	}
}
