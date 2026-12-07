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

// An unrecognized provider status must be Unknown, never Stopped:
// Release skips Archive on Stopped, so a new live enum value mapped to
// Stopped would strand a running VM. Known terminal suffixes stay Stopped.
func TestGrokStatusUnknownProviderStatus(t *testing.T) {
	for _, tc := range []struct {
		status string
		want   Status
	}{
		{"COMPOSER_STATUS_COMPLETED", Stopped},
		{"COMPOSER_STATUS_CANCELLED", Stopped},
		{"COMPOSER_STATUS_ARCHIVED", Stopped},
		{"COMPOSER_STATUS_SUCCEEDED", Stopped},
		{"COMPOSER_STATUS_FINISHED", Finished},
		{"COMPOSER_STATUS_PAUSED", Unknown},
		{"COMPOSER_STATUS_QUEUED", Unknown},
		{"SOME_FUTURE_LIVE_STATE", Unknown},
		{"", Unknown},
	} {
		t.Run(tc.status, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"composer":{"composer":{"status":%q,"isArchived":false}}}`, tc.status)
			}))
			defer srv.Close()
			oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
			rpcToken = func() (string, error) { return "tok", nil }
			rpcEndpoint = srv.URL + "/"
			rpcHTTPClient = srv.Client()
			t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
			if got := (grok{}).Status(context.Background(), &session.Session{Agent: "a"}); got != tc.want {
				t.Errorf("Status(%q) = %v, want %v", tc.status, got, tc.want)
			}
		})
	}
}

// A finished agent's VM is still up until Grok recycles it, so rm must
// archive it rather than treat it as already released.
func TestGrokReleaseArchivesFinishedAgent(t *testing.T) {
	var archived atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "ArchiveBackgroundComposer") {
			archived.Store(true)
			fmt.Fprint(w, `{}`)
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
	if err := (grok{}).Release(context.Background(), &session.Session{Agent: "a"}); err != nil {
		t.Fatalf("Release = %v", err)
	}
	if !archived.Load() {
		t.Error("Release did not archive a finished agent")
	}
}
