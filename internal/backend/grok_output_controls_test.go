package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

func TestGrokLaunchFailureSingleLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, "bad\x1b[31mRED\nFAKE LOG line")
	}))
	t.Cleanup(srv.Close)
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint, rpcHTTPClient = srv.URL+"/", srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
	s := &session.Session{ID: "1207-150000", Repo: "o/r", Branch: "main"}
	err := (grok{}).launch(context.Background(), s, "prompt")
	if err == nil {
		t.Fatal("launch with failing Grok request succeeded")
	}
	msg := err.Error()
	if strings.ContainsAny(msg, "\x1b\n") || !strings.Contains(msg, "FAKE LOG line") {
		t.Errorf("launch failure output = %q", msg)
	}
}
