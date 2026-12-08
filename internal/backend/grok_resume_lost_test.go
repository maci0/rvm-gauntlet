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

// TestGrokResumeLostResponseAdoptsOnce: the follow-up POST lands
// server-side but its reply is dropped (ambiguous failure). Resume must
// reconcile by re-reading status: finding the agent left Finished, it
// adopts the landed follow-up (resumed=true, one send) instead of
// returning the RPC error — the next poll re-reading Finished could
// otherwise send a second identical follow-up. A genuine send failure
// (status still Finished) must still error and allow a retry send.
func TestGrokResumeLostResponseAdoptsOnce(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var followups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "AddAsyncFollowupBackgroundComposer") {
			// First send lands server-side, then the reply is dropped:
			// 503 after recording the follow-up.
			if followups.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"error":"lost"}`)
				return
			}
			fmt.Fprint(w, `{}`)
			return
		}
		if followups.Load() > 0 {
			fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_RUNNING"}}}`)
			return
		}
		fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_FINISHED"}}}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	s := &session.Session{ID: "20261208-120100", Agent: "bc-1"}
	resumed, err := (grok{}).Resume(context.Background(), s)
	if err != nil || !resumed {
		t.Fatalf("lost-response Resume = %v, %v; want true, nil (adopt landed follow-up)", resumed, err)
	}
	if got := followups.Load(); got != 1 {
		t.Fatalf("follow-ups = %d, want 1 (no duplicate send after reconcile)", got)
	}
	// Sequential rerun stays a no-op: status is RUNNING now.
	if got, err := (grok{}).Resume(context.Background(), s); err != nil || got {
		t.Errorf("rerun Resume = %v, %v; want false, nil", got, err)
	}
	if got := followups.Load(); got != 1 {
		t.Errorf("follow-ups after rerun = %d, want 1", got)
	}
}

// TestGrokResumeSendFailureStillErrors: a send that never landed (status
// still Finished on the reconcile read) keeps the error, so the caller
// warns and a later poll retries the send.
func TestGrokResumeSendFailureStillErrors(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var followups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "AddAsyncFollowupBackgroundComposer") {
			followups.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"error":"down"}`)
			return
		}
		fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_FINISHED"}}}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	s := &session.Session{ID: "20261208-120200", Agent: "bc-1"}
	resumed, err := (grok{}).Resume(context.Background(), s)
	if err == nil || resumed {
		t.Fatalf("failed-send Resume = %v, %v; want false, error", resumed, err)
	}
	if got := followups.Load(); got != 1 {
		t.Errorf("follow-up attempts = %d, want 1 (single-attempt RPC, no retry storm)", got)
	}
}
