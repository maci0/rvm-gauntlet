package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/sshtest"
)

// logs() is tail -F over streamCmd: it only ends on cancel (Ctrl-C),
// which streamCmd joins against os.Stdin — a seam-free join a test
// pipe cannot EOF, so a faithful cancel test would hang rather than
// fail. Pin streamCmd's reachable branches instead (completion and
// nonzero exit); logs' one-line Canceled->nil mapping rides them.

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
