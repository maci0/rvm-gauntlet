package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rpc() carries the grok login token: a redirect to a different host must
// be refused before the token can follow it there. A same-host hop still
// works.
func TestRPCRedirectRefusedCrossHost(t *testing.T) {
	var leaked atomic.Bool
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Authorization"), "SECRET") {
			leaked.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "GetBackgroundComposerInfo"):
			http.Redirect(w, r, evil.URL+"/steal", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC, oldBase := rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase
	rpcToken = func() (string, error) { return "SECRET", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	rpcBackoffBase = time.Millisecond
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient, rpcBackoffBase = oldTok, oldEP, oldHC, oldBase })

	err := rpc(context.Background(), "GetBackgroundComposerInfo", map[string]string{"bcId": "a"}, &struct{}{})
	if err == nil {
		t.Error("rpc() followed a cross-host redirect carrying the token")
	}
	if leaked.Load() {
		t.Error("token reached the foreign host")
	}

	// Same-host hop: allowed (307 preserves the POST body).
	same := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "final") {
			var _ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			return
		}
		http.Redirect(w, r, "/final", http.StatusTemporaryRedirect)
	}))
	defer same.Close()
	rpcEndpoint = same.URL + "/"
	var out struct {
		OK bool `json:"ok"`
	}
	if err := rpc(context.Background(), "GetBackgroundComposerInfo", map[string]string{"bcId": "a"}, &out); err != nil || !out.OK {
		t.Errorf("rpc() same-host redirect err=%v ok=%v, want the final body", err, out.OK)
	}
}
