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

// TestGrokReleaseUnknownDoesNotArchive: grok Release with an unreadable
// (Unknown) status must NOT issue an Archive RPC. Archiving blind and
// reporting success would forget a maybe-live agent with no handle;
// failing closed keeps the session so rm can retry.
func TestGrokReleaseUnknownDoesNotArchive(t *testing.T) {
	var archives atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == rpcEndpointPath("GetBackgroundComposerInfo"):
			w.WriteHeader(http.StatusBadRequest) // permanent read failure -> Unknown
			fmt.Fprint(w, `{"message":"gone"}`)
		case r.URL.Path == rpcEndpointPath("ArchiveBackgroundComposer"):
			archives.Add(1)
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

	err := grok{}.Release(context.Background(), &session.Session{Agent: "a"})
	if archives.Load() != 0 {
		t.Fatalf("Release archived blind on Unknown status (archives=%d)", archives.Load())
	}
	if err == nil {
		t.Fatal("Release on Unknown returned nil; want a surfaced error keeping the session")
	}
}
