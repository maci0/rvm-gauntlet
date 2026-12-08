package backend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// During the address wait an unreadable agent status (dead login, provider
// down) reads Unknown and the wait keeps polling — tolerating a transient
// Unknown is right — but the cause was discarded, so the eventual timeout
// error named neither the agent nor why its status could not be read.
// The wait's failure must carry the last status cause.
type unknownCloud struct{ fakeCloud }

func (unknownCloud) StatusErr(context.Context, *session.Session) (Status, error) {
	return Unknown, errors.New("provider unreachable: login expired")
}

func TestProvisionWaitTimeoutNamesStatusCause(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	client := &ntfy.Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: time.Millisecond}
	s := &session.Session{ID: "1207-150000", Backend: "grok", Dir: "/tmp", Repo: "o/r"}
	launch := func(ctx context.Context, s *session.Session, prompt string) error {
		s.Agent = "agent-123"
		return nil
	}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me"
	old := AddressTimeout
	AddressTimeout = 20 * time.Millisecond
	defer func() { AddressTimeout = old }()
	env := Env{PubKey: key, Notify: client, Log: io.Discard}
	err := provisionCloud(context.Background(), unknownCloud{}, s, env, 540, launch)
	if err == nil || !strings.Contains(err.Error(), "login expired") {
		t.Fatalf("provisionCloud error = %v; want the last status cause named", err)
	}
	if !strings.Contains(err.Error(), "agent-123") {
		t.Fatalf("provisionCloud error %q does not name the agent", err)
	}
}
