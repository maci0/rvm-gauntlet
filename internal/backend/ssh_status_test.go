package backend

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/retry"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/sshtest"
)

// sshServer.Status is the `ls`/`status` reachability probe for plain-SSH
// sessions: Running when the server answers, Unknown when it does not.
// It was at 0% coverage — a regression returning a constant would pass
// every other test, since the CLI fixtures probe through their own path.
func TestSSHServerStatusProbe(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("RVM_SSH_KEY", "")
	t.Setenv("SSH_AUTH_SOCK", "")
	srv := sshtest.Start(t, client, server)
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Transport: session.TransportSSH, Addr: srv.Addr, User: "tester"}
	// One attempt: the unreachable cases below must fail fast, not ride
	// the default 5-retry backoff (the session knob Dial/Probe honor).
	s.DialRetry = &retry.Policy{Attempts: 1, Base: time.Millisecond, Max: time.Millisecond}
	if got := (sshServer{}).Status(context.Background(), s); got != Running {
		t.Errorf("Status(reachable) = %v, want Running", got)
	}
	// Unreachable: a closed listener's address.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := ln.Addr().String()
	_ = ln.Close()
	s.Addr = dead
	if got := (sshServer{}).Status(context.Background(), s); got != Unknown {
		t.Errorf("Status(unreachable %s) = %v, want Unknown", dead, got)
	}
	// Cancelled context: never Running.
	s.Addr = srv.Addr
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := (sshServer{}).Status(ctx, s); got != Unknown {
		t.Errorf("Status(cancelled) = %v, want Unknown", got)
	}
}
