package backend

import (
	"net/http/httptest"
	"testing"
)

// stubRPC points the grok RPC seams at srv with a fixed token for the test's
// duration, restoring the previous seams afterwards.
func stubRPC(t *testing.T, srv *httptest.Server) {
	t.Helper()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
}
