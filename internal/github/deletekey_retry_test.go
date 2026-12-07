package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/retry"
)

// TestDeleteDeployKeyRetriesTransient: DeleteDeployKey is a naturally
// idempotent operation (delete by id; a key already gone is 404, which
// DeleteDeployKey maps to success), so a transient failure mid-delete —
// a 503, or a lost response after the server applied the delete — must
// be retried by api like a GET, not strand the session on the first
// attempt. rm/rollback rerun the whole removal after such a failure,
// but each rerun pays a full machine probe; the retry belongs here,
// inside the one call whose rerun is provably safe.
func TestDeleteDeployKeyRetriesTransient(t *testing.T) {
	var deletes atomic.Int32
	gone := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || !strings.HasSuffix(r.URL.Path, "/keys/7") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch deletes.Add(1) {
		case 1:
			// Transient before applying: the key still exists.
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"message":"try again"}`)
		case 2:
			// Applies server-side, then the reply is lost (connection
			// dropped): the retry finds the key gone (404) and must
			// converge to success, not error.
			gone = true
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, _ := hj.Hijack()
				_ = conn.Close()
			}
		default:
			if gone {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"message":"Not Found"}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	t.Cleanup(func() { apiBase = old })

	// Millisecond backoff: this proves the attempt count converges, it must
	// not burn Network's real 2s+4s waits (the retry-after timing itself is
	// retry's job, pinned in internal/retry with a virtual clock).
	fast := retry.Policy{Attempts: 5, Base: time.Millisecond, Max: time.Millisecond}
	c := &Client{token: "tok", http: srv.Client(), retryPolicy: &fast}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := c.DeleteDeployKey(ctx, "o/r", 7); err != nil {
		t.Fatalf("DeleteDeployKey over transient+lost-response: %v (must retry and converge)", err)
	}
	if got := deletes.Load(); got < 3 {
		t.Errorf("DELETE attempts = %d, want at least 3 (503, lost response, 404-gone)", got)
	}
	// A plain sequential rerun converges too: gone key, 404, success.
	if err := c.DeleteDeployKey(ctx, "o/r", 7); err != nil {
		t.Fatalf("second DeleteDeployKey (already gone): %v", err)
	}
}
