package backend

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
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// Transient-failure retries apply to reads only: GetBackgroundComposerInfo
// retries a 503, while the mutating ArchiveBackgroundComposer gets exactly
// one attempt (status polls and release must not diverge on this).
func TestRPCRetryPolicyByMethod(t *testing.T) {
	if got := rpcAttempts("GetBackgroundComposerInfo"); got != retry.Network.Attempts {
		t.Errorf("read attempts = %d, want Network policy %d", got, retry.Network.Attempts)
	}
	if got := rpcAttempts("ArchiveBackgroundComposer"); got != 1 {
		t.Errorf("mutating attempts = %d, want 1", got)
	}

	var hits atomic.Int32
	var archives atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if strings.HasSuffix(r.URL.Path, "ArchiveBackgroundComposer") {
			archives.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"message":"try again"}`)
			return
		}
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"composer":{"composer":{"status":"COMPOSER_STATUS_RUNNING","isArchived":false}}}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC, oldBase := rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = func() *http.Client { return srv.Client() }
	// Millisecond backoff: this proves attempt counts, not wall-clock waits
	// (retry timing is internal/retry's, on a virtual clock).
	rpcBackoffBase = time.Millisecond
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase = oldTok, oldEP, oldHC, oldBase })

	ctx := context.Background()
	if got := (grok{}).Status(ctx, &session.Session{Agent: "a"}); got != Running {
		t.Errorf("Status after one 503 = %v, want Running (read retried)", got)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("read hits = %d, want 2 (503 then 200)", got)
	}

	hits.Store(0)
	archives.Store(0)
	err := grok{}.Release(ctx, &session.Session{Agent: "a"})
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("Release err = %v, want 503 surfaced", err)
	}
	// Release reads status first (its first Get 503s here, so the read
	// retries once) then archives exactly once: the mutation still gets
	// one attempt, never a retry.
	if got := archives.Load(); got != 1 {
		t.Errorf("mutating method attempts = %d, want 1", got)
	}
	if got := hits.Load(); got != 3 {
		t.Errorf("Release hits = %d, want 3 (retried status read + one archive)", got)
	}
}
