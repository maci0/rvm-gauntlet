package backend

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/ntfy"
	"github.com/maci0/sortie/internal/session"
)

// A Grok agent that stops before posting its address usually says why in chat (a refusal, a failed
// step); Grok returns no terminal output, so the launch error quotes the agent's last message,
// on one line, controls stripped, capped.
func TestGrokLaunchFailureQuotesAgentMessage(t *testing.T) {
	long := strings.Repeat("x", 2*maxAgentMessageBytes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetBackgroundComposerInfo"):
			fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_ERROR"}}}`)
		case strings.HasSuffix(r.URL.Path, "/GetBackgroundComposerConversation"):
			fmt.Fprintf(w, `{"conversation":[
				{"type":"MESSAGE_TYPE_HUMAN","text":"launch prompt"},
				{"type":"MESSAGE_TYPE_AI","text":"I won't start\nan SSH server\u001b[31m here. %s"},
				{"type":"MESSAGE_TYPE_AI","text":""}]}`, long)
		default:
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	oldTok, oldEP, oldHC := rpcToken, rpcEndpoint, rpcHTTPClient
	rpcToken = func() (string, error) { return "tok", nil }
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	t.Cleanup(func() { rpcToken, rpcEndpoint, rpcHTTPClient = oldTok, oldEP, oldHC })

	ntfySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ntfySrv.Close()
	env := Env{
		PubKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me",
		Notify: &ntfy.Client{Base: ntfySrv.URL + "/", HTTP: ntfySrv.Client(), PollEvery: time.Millisecond},
		Log:    io.Discard,
	}
	s := &session.Session{ID: "1207-150000", Backend: "grok", Dir: "/tmp", Repo: "o/r"}
	launch := func(ctx context.Context, s *session.Session, prompt string) error {
		s.Agent = "bc-1"
		return nil
	}
	err := provisionCloud(context.Background(), grok{}, s, env, grokWaitS, launch)
	if err == nil {
		t.Fatal("provisionCloud succeeded; want the failed agent's error")
	}
	msg := err.Error()
	if !strings.Contains(msg, `agent's last message: "I won't start an SSH server`) || strings.ContainsAny(msg, "\x1b\n") {
		t.Fatalf("error %q does not quote the agent's last message on one line without controls", msg)
	}
	if strings.Contains(msg, long) {
		t.Fatalf("error carries the whole %d-byte message; want it capped at %d", len(long), maxAgentMessageBytes)
	}
}
