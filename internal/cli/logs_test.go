package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/sshtest"
)

// logs() is tail -F over streamCmd: it only ends on cancel (Ctrl-C).
// streamCmd runs the remote command on the caller's ctx, so cancelling
// closes the SSH connection and the join returns promptly — the cancel
// branch is reachable hermetically with a long-running remote command
// and a cancellable ctx (no stdin seam needed: os.Stdin is unused by
// the fake server's exec). Pin it directly: logs must propagate
// context.Canceled (Main maps it to exit 130), never swallow it to nil
// (the regression the logs comment records made logs exit 0 on Ctrl-C).

// streamCmd on its own: a command that finishes normally returns through
// the done channel (not the cancel branch), its output lands on the app
// writers, and a nonzero remote exit surfaces as an error.
func TestStreamCmdRunsToCompletion(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("RVM_SSH_KEY", "")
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

// TestStreamCmdCancel: cancelling the ctx mid-stream must return
// promptly with context.Canceled — not pin the join on os.Stdin or the
// remote command, and not swallow the cancel to nil (the regression
// logs() recorded made it exit 0 on Ctrl-C; logs is a one-line
// delegation to streamCmd, so this branch is its propagation path).
// The remote command sleeps far past the cancel; only the ctx-close
// teardown can end it. `exec` makes the server process the sleep
// itself, so the test server's kill-on-hangup reaps it directly
// instead of orphaning a grandchild holding the output pipe.
func TestStreamCmdCancel(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("RVM_SSH_KEY", "")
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
