package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// The status re-read under the resume lock must propagate its error like
// the first check: an RPC failure there folded into (false, nil)
// — a silent "not finished" — while Resume's contract is that an
// unreadable status is a failure the caller warns on. First check says
// Finished, the recheck fails with a permanent 400 (a 503 would burn
// the read-only retry backoff).
func TestGrokResumeRecheckErrorPropagates(t *testing.T) {
	var statusCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "GetBackgroundComposerInfo") {
			if statusCalls.Add(1) == 1 {
				fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_FINISHED"}}}`)
				return
			}
			http.Error(w, `{"code":"invalid"}`, http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"runId":"run-1"}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
	got, err := (grok{}).Resume(context.Background(), &session.Session{Agent: "bc-1"})
	if got || err == nil {
		t.Fatalf("Resume = %v, %v; want false with the recheck cause", got, err)
	}
	if !strings.Contains(err.Error(), "bc-1") {
		t.Fatalf("Resume error %q does not name the agent", err)
	}
}
