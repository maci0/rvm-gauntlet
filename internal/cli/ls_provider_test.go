package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/sshtest"
)

// A provider session carries transport ssh, but the provider owns the machine state: ls must ask it,
// not dial. A stopped machine that still answers SSH is stopped, and ls pays no handshake for it.
func TestLSProviderStatusFromPlugin(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("SORTIE_SSH_KEY", "")
	t.Setenv("SSH_AUTH_SOCK", "")
	srv := sshtest.Start(t, client, server)

	binDir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
  status) printf '{"status":"stopped"}\n' ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, backend.ProviderBinary("fake")), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	store := session.Store{Dir: filepath.Join(client, "state")}
	s := &session.Session{
		ID: "1207-160000", Backend: "provider", Provider: "fake", Agent: "inst-42",
		Transport: session.TransportSSH, Addr: srv.Addr, User: "tester", Repo: "o/r", Branch: "main",
		Created: time.Now(),
	}
	if err := store.Save(s); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	app := &App{Version: "test", Out: &out, Err: &errBuf, Store: store}
	before := srv.Conns()
	if err := app.dispatch(context.Background(), []string{"-o", "json", "ls"}); err != nil {
		t.Fatalf("ls: %v\n%s", err, errBuf.String())
	}
	if got := srv.Conns() - before; got != 0 {
		t.Fatalf("ls dialed a provider session's machine %d times, want 0 (the provider reports the state)", got)
	}
	if !strings.Contains(out.String(), `"machine":"stopped"`) {
		t.Fatalf("ls did not take the provider's status:\n%s", out.String())
	}
}
