//go:build unix

package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// fakeGrokEnvServer is a stateful stand-in for the personal-environment
// RPCs: every Set replaces the stored document, Get reads it back.
func fakeGrokEnvServer(t *testing.T, initial string) {
	t.Helper()
	var mu sync.Mutex
	stored := initial
	seen := map[string]bool{initial: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/SetPersonalEnvironmentJson"):
			if !seen[body["environmentJson"]] {
				stored = body["environmentJson"]
				seen[stored] = true
			}
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetPersonalEnvironmentJson"):
			_ = json.NewEncoder(w).Encode(map[string]string{"environmentJson": stored})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })
}

func bootCommand(t *testing.T, envJSON string) string {
	t.Helper()
	var obj struct {
		Terminals []map[string]string `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(envJSON), &obj); err != nil {
		t.Fatalf("stored environment is not JSON: %v\n%s", err, envJSON)
	}
	for _, term := range obj.Terminals {
		if term["name"] == bootTerminal {
			return term["command"]
		}
	}
	return ""
}

// Two launches for one repo race their boot-terminal deploy/restore: B
// replaces A's boot terminal before A's VM has booted, so A's restore
// must not strip B's terminal — it removes only the terminal it
// deployed itself. B's restore then leaves the user's environment with
// no boot terminal. The pre-fix restore replayed a snapshot taken
// before B ever ran, deleting B's boot setup as a side effect.
func TestBootTailcatRestoreKeepsPeerTerminal(t *testing.T) {
	fakeGrokEnvServer(t, `{"install":"make deps"}`)
	ctx := context.Background()
	env := Env{PubKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me",
		Notify: &ntfy.Client{Base: "https://ntfy.sh/"}}
	sess := func(id, topic string) *session.Session {
		return &session.Session{ID: id, Backend: "grok", Repo: "o/r", Dir: t.TempDir(), Topic: topic}
	}
	restoreA, err := bootTailcat(ctx, sess("20261208-020101", "rvm-topicaaaa"), env)
	if err != nil {
		t.Fatal(err)
	}
	restoreB, err := bootTailcat(ctx, sess("20261208-020102", "rvm-topicbbbb"), env)
	if err != nil {
		t.Fatal(err)
	}
	gotB, err := grokEnvJSON(ctx, "github.com/o/r")
	if err != nil {
		t.Fatal(err)
	}
	cmdB := bootCommand(t, gotB)
	if cmdB == "" {
		t.Fatalf("B's boot terminal missing after B deployed:\n%s", gotB)
	}
	restoreA()
	got, err := grokEnvJSON(ctx, "github.com/o/r")
	if err != nil {
		t.Fatal(err)
	}
	if cmd := bootCommand(t, got); cmd != cmdB {
		t.Fatalf("A's restore changed B's boot terminal (%q -> %q):\n%s", cmdB, cmd, got)
	}
	restoreB()
	got, err = grokEnvJSON(ctx, "github.com/o/r")
	if err != nil {
		t.Fatal(err)
	}
	if cmd := bootCommand(t, got); cmd != "" {
		t.Fatalf("B's restore left a boot terminal (%q):\n%s", cmd, got)
	}
	if !sameJSON(got, `{"install":"make deps","terminals":[]}`) {
		t.Fatalf("environment after both restores = %s, want user's keys and no boot terminal", got)
	}
}
