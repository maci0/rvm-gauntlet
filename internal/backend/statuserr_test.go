package backend

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// StatusErr must carry the cause that made the state Unknown: a token
// failure, a provider 4xx, or an unrecognized status string. Folding it
// into a bare Unknown hid a dead grok login behind "unknown" in ls and
// a generic Release refusal with no actionable cause.
func TestGrokStatusErrCarriesCause(t *testing.T) {
	t.Run("token failure", func(t *testing.T) {
		oldTok := rpcToken
		rpcToken = func() (string, error) { return "", errors.New("no grok login in ~/.grok/auth.json; run grok login") }
		t.Cleanup(func() { rpcToken = oldTok })
		st, err := (grok{}).StatusErr(context.Background(), &session.Session{Agent: "bc-1"})
		if st != Unknown || err == nil || !strings.Contains(err.Error(), "grok login") {
			t.Fatalf("StatusErr = %v, %v; want Unknown with login cause", st, err)
		}
		// Resume must surface it, not report a silent (false, nil).
		if got, rerr := (grok{}).Resume(context.Background(), &session.Session{Agent: "bc-1"}); got || rerr == nil {
			t.Fatalf("Resume = %v, %v; want false with cause", got, rerr)
		}
		// Release must name it too.
		if rerr := (grok{}).Release(context.Background(), &session.Session{Agent: "bc-1"}); rerr == nil || !strings.Contains(rerr.Error(), "grok login") {
			t.Fatalf("Release = %v; want cause naming login", rerr)
		}
	})
	t.Run("unrecognized status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"composer":{"composer":{"status":"SOME_FUTURE_LIVE_STATE"}}}`))
		}))
		defer srv.Close()
		oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
		rpcToken = func() (string, error) { return "tok", nil }
		rpcEndpoint = srv.URL + "/"
		rpcHTTPClient = srv.Client()
		t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
		st, err := (grok{}).StatusErr(context.Background(), &session.Session{Agent: "bc-1"})
		if st != Unknown || err == nil || !strings.Contains(err.Error(), "SOME_FUTURE_LIVE_STATE") {
			t.Fatalf("StatusErr = %v, %v; want Unknown naming the status", st, err)
		}
	})
	t.Run("known status has no error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_RUNNING"}}}`))
		}))
		defer srv.Close()
		oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
		rpcToken = func() (string, error) { return "tok", nil }
		rpcEndpoint = srv.URL + "/"
		rpcHTTPClient = srv.Client()
		t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
		st, err := (grok{}).StatusErr(context.Background(), &session.Session{Agent: "bc-1"})
		if st != Running || err != nil {
			t.Fatalf("StatusErr = %v, %v; want Running, nil", st, err)
		}
	})
}
