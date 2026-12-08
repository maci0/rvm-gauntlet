package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// Two concurrent Resume callers (wait and attach polling on independent
// timers, or status beside attach) must send one follow-up between them:
// each reads Finished, but the per-session lock serializes check-and-send
// and the loser re-reads status inside the lock, seeing RUNNING once the
// winner's follow-up lands. Without the lock every caller sends, and a
// sequential rerun after the resume must stay a no-op too.
func TestGrokResumeConcurrentSendsOnce(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var followups atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "AddAsyncFollowupBackgroundComposer") {
			followups.Add(1)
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

	s := &session.Session{ID: "20261208-120000", Agent: "bc-1"}
	var wg sync.WaitGroup
	resumed := make([]bool, 4)
	for i := range resumed {
		wg.Go(func() { resumed[i], _ = (grok{}).Resume(context.Background(), s) })
	}
	wg.Wait()
	if got := followups.Load(); got != 1 {
		t.Errorf("concurrent Resume follow-ups = %d, want 1", got)
	}
	sends := 0
	for _, r := range resumed {
		if r {
			sends++
		}
	}
	if sends != 1 {
		t.Errorf("concurrent Resume claimed %d resumes, want exactly 1", sends)
	}
	if got, err := (grok{}).Resume(context.Background(), s); err != nil || got {
		t.Errorf("sequential Resume after resume = %v, %v; want false, nil", got, err)
	}
	if got := followups.Load(); got != 1 {
		t.Errorf("follow-ups after sequential rerun = %d, want 1", got)
	}
}
