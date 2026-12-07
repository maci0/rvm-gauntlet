package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestGrokReleaseIdempotent: calling Release twice on an already-archived
// agent must converge to success, not fail. rm is retried after a crash
// between Release and session removal; a second Archive on an archived
// composer may error server-side, stranding the session forever. The
// second execution reads status first and skips the archive when the
// agent is already stopped/archived.
func TestGrokReleaseIdempotent(t *testing.T) {
	var archives atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == rpcEndpointPath("GetBackgroundComposerInfo"):
			fmt.Fprint(w, `{"composer":{"composer":{"status":"COMPOSER_STATUS_ARCHIVED","isArchived":true}}}`)
		case r.URL.Path == rpcEndpointPath("ArchiveBackgroundComposer"):
			// Second archive errors, like a stateful provider that rejects
			// archiving an already-archived agent.
			if archives.Add(1) > 1 {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"message":"already archived"}`)
				return
			}
			// First server-side archive succeeds but the reply is lost is
			// not simulated here; this handler models the sequential rerun.
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = func() *http.Client { return srv.Client() }
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	ctx := context.Background()
	s := &session.Session{ID: "1207-150000", Agent: "agent-1"}
	if err := (grok{}).Release(ctx, s); err != nil {
		t.Fatalf("first Release (already archived): %v", err)
	}
	if err := (grok{}).Release(ctx, s); err != nil {
		t.Fatalf("second Release: %v (rerun must converge)", err)
	}
	if got := archives.Load(); got != 0 {
		t.Errorf("Archive called %d times, want 0 (already archived agent needs no archive)", got)
	}
}

// TestGrokReleaseLostResponse: Archive lands server-side but the reply is
// dropped. rpc never retries the mutation (rpcAttempts=1), Release returns
// the error, and the caller retries Release. The retry must reconcile by
// status (now archived) and succeed without a second archive.
func TestGrokReleaseLostResponse(t *testing.T) {
	var archives atomic.Int32
	var archived atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == rpcEndpointPath("GetBackgroundComposerInfo"):
			if archived.Load() {
				fmt.Fprint(w, `{"composer":{"composer":{"status":"COMPOSER_STATUS_ARCHIVED","isArchived":true}}}`)
			} else {
				fmt.Fprint(w, `{"composer":{"composer":{"status":"COMPOSER_STATUS_RUNNING","isArchived":false}}}`)
			}
		case r.URL.Path == rpcEndpointPath("ArchiveBackgroundComposer"):
			archives.Add(1)
			archived.Store(true)
			// Fail the first archive as a lost response / transient 503 after
			// applying the change server-side.
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"message":"try again"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = func() *http.Client { return srv.Client() }
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	ctx := context.Background()
	s := &session.Session{ID: "1207-150000", Agent: "agent-1"}
	if err := (grok{}).Release(ctx, s); err == nil {
		t.Fatal("first Release: want error from the lost-response 503")
	}
	if err := (grok{}).Release(ctx, s); err != nil {
		t.Fatalf("retry Release after lost response: %v (must adopt the applied archive)", err)
	}
	if got := archives.Load(); got != 1 {
		t.Errorf("Archive calls = %d, want 1 (retry must not re-archive)", got)
	}
}

func rpcEndpointPath(method string) string {
	// rpc concatenates rpcEndpoint+method; httptest sets rpcEndpoint to
	// srv.URL+"/", so the request path is "/"+method.
	return "/" + method
}
