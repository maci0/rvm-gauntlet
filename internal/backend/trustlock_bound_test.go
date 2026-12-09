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

	"github.com/maci0/sortie/internal/session"
)

// A waiter breaks a trust lock it has seen unchanged for staleAfter, so work under the lock must
// end before then: Resume's status re-check hanging on the provider must not hold the lock past it,
// or a second Resume breaks in and sends a duplicate follow-up.
func TestResumeBoundsWorkUnderLock(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	oldStale := staleAfter
	staleAfter = 400 * time.Millisecond
	t.Cleanup(func() { staleAfter = oldStale })
	var calls atomic.Int32
	quit := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetBackgroundComposerInfo") && calls.Add(1) == 1 {
			fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_FINISHED"}}}`)
			return
		}
		select { // the provider hangs
		case <-r.Context().Done():
		case <-quit:
		}
	}))
	defer srv.Close()
	defer close(quit)
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	done := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := (grok{}).Resume(context.Background(), &session.Session{ID: "20261210-120000", Agent: "bc-1"})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("Resume succeeded against a hung provider; want the recheck's error")
		}
		if d := time.Since(start); d >= staleAfter {
			t.Errorf("Resume held the lock %s; want under staleAfter %s", d, staleAfter)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Resume still holds the lock after 5s")
	}
}
