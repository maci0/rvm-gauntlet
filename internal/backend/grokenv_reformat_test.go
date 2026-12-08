//go:build unix

package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// A server that stores the JSON value but returns it reformatted
// (compact, unescaped) read back must still verify: deployOneGrokEnv
// compares values (sameJSON), not the written text, or every launch
// whose environment holds non-ASCII text would report the write lost.
func TestDeployOneGrokEnvReformattedReadback(t *testing.T) {
	var mu sync.Mutex
	stored := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/SetPersonalEnvironmentJson"):
			var v any
			if err := json.Unmarshal([]byte(body["environmentJson"]), &v); err != nil {
				t.Error(err)
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(v)
			stored = buf.String()
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/GetPersonalEnvironmentJson"):
			_ = json.NewEncoder(w).Encode(map[string]string{"environmentJson": stored})
		}
	}))
	t.Cleanup(srv.Close)
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	envJSON := "{\"install\":\"café <deps>\",\"terminals\":[]}"
	if err := deployOneGrokEnv(context.Background(), "github.com/o/r", envJSON, time.Now()); err != nil {
		t.Errorf("reformatted readback rejected: %v", err)
	}
}
