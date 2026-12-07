package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// nameAgent sends the run's title in newName: the field the server applies (others clear the title).
func TestNameAgent(t *testing.T) {
	var path string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = func() *http.Client { return srv.Client() }
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	s := &session.Session{ID: "20261207-135709", Agent: "bc-1", Repo: "maci0/guild-rebrew", Branch: "main"}
	if err := nameAgent(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if path != "/RenameBackgroundComposer" {
		t.Errorf("path %q", path)
	}
	if body["bcId"] != "bc-1" || body["newName"] != "gauntlet maci0/guild-rebrew@main (20261207-135709)" {
		t.Errorf("body %v", body)
	}
}
