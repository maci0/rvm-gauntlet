package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/sshtest"
)

// logs() is tail -F over streamCmd and ends only on cancel (Ctrl-C): it
// must propagate context.Canceled (Main maps it to exit 130), never nil
// (exit 0). streamCmd runs the remote command on the caller's ctx, so a
// long-running remote command and a cancellable ctx reach the cancel
// branch hermetically (the fake server's exec does not use os.Stdin).

// A command that finishes normally returns through streamCmd's done
// channel (not the cancel branch), its output lands on the app writers,
// and a nonzero remote exit surfaces as an error.
func TestStreamCmdRunsToCompletion(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("SORTIE_SSH_KEY", "")
	t.Setenv("SSH_AUTH_SOCK", "")
	srv := sshtest.Start(t, client, server)
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Transport: session.TransportSSH, Addr: srv.Addr, User: "tester"}
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{Out: out, Err: errb, Store: session.Store{Dir: t.TempDir()}}
	if err := app.streamCmd(context.Background(), s, "echo hello-stream"); err != nil {
		t.Fatalf("streamCmd echo = %v", err)
	}
	if out.String() != "hello-stream\n" {
		t.Errorf("streamCmd out = %q, want %q", out.String(), "hello-stream\n")
	}
	if err := app.streamCmd(context.Background(), s, "exit 5"); err == nil || !strings.Contains(err.Error(), "5") {
		t.Errorf("streamCmd exit 5 = %v, want an error naming status 5", err)
	}
}

// TestStreamCmdCancel: cancelling the ctx mid-stream returns promptly
// with context.Canceled, neither blocked on os.Stdin or the remote command
// nor swallowed to nil (logs delegates to streamCmd, so this is its
// propagation path). The remote command sleeps far past the cancel, so
// only the ctx-close teardown ends it; `exec` makes the server process
// the sleep itself, so the test server's kill-on-hangup reaps it instead
// of orphaning a grandchild holding the output pipe.
func TestStreamCmdCancel(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("SORTIE_SSH_KEY", "")
	t.Setenv("SSH_AUTH_SOCK", "")
	srv := sshtest.Start(t, client, server)
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Transport: session.TransportSSH, Addr: srv.Addr, User: "tester"}
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{Out: out, Err: errb, Store: session.Store{Dir: t.TempDir()}}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	if err := app.streamCmd(ctx, s, "exec sleep 60"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled streamCmd = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("cancelled streamCmd took %v; cancel must unblock promptly, not wait out the remote sleep", d)
	}
}
