package backend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A non-200 RPC error carries its numeric Code (like github's
// statusError), not only the status text: callers match it with
// errors.As, not substrings.
func TestRPCErrorCarriesCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Custom reason phrase: the code, not the text, is the contract.
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"gone"}`)
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	err := rpc(context.Background(), "ArchiveBackgroundComposer", map[string]string{"bcId": "a"}, nil)
	if err == nil {
		t.Fatal("rpc 404 err = nil, want coded status error")
	}
	var se *rpcStatusError
	if !errors.As(err, &se) || se.Code != http.StatusNotFound {
		t.Errorf("rpc err = %v (%T), want rpcStatusError code 404", err, err)
	}
	if !strings.Contains(err.Error(), "404 Not Found") || !strings.Contains(err.Error(), "gone") {
		t.Errorf("err text %q lost status + body snippet", err)
	}
}
