package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/sshtest"
)

func TestProviderFlagValidation(t *testing.T) {
	t.Setenv("SORTIE_BACKEND", "")
	t.Setenv("SORTIE_PROVIDER", "")

	if _, err := parseRunFlags([]string{"--backend=ssh", "--host=box", "--provider=foo"}); err == nil {
		t.Error("--provider accepted on ssh backend")
	}
	if _, err := parseRunFlags([]string{"--backend=ssh", "--host=box", "--provider-opt=a=b"}); err == nil {
		t.Error("--provider-opt accepted on ssh backend")
	}
	if _, err := parseRunFlags([]string{"--backend=provider", "--provider=foo", "--message=hi"}); err == nil {
		t.Error("--message accepted on provider backend")
	}
	if _, err := parseRunFlags([]string{"--backend=provider", "--provider=foo", "--host=box"}); err == nil {
		t.Error("--host accepted on provider backend")
	}

	// SORTIE_PROVIDER must not break non-provider backends.
	t.Setenv("SORTIE_PROVIDER", "myprov")
	f, err := parseRunFlags([]string{"--backend=ssh", "--host=box"})
	if err != nil || f.provider != "" {
		t.Errorf("ssh with SORTIE_PROVIDER: %+v, %v", f, err)
	}
	f, err = parseRunFlags([]string{"--backend=provider", "--provider-opt=size=large", "--provider-opt=tag=ci"})
	if err != nil || f.provider != "myprov" || f.providerOpts["size"][0] != "large" || f.providerOpts["tag"][0] != "ci" {
		t.Errorf("provider with SORTIE_PROVIDER: %+v, %v", f, err)
	}
}

func TestProviderEndToEndShellLifecycle(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	t.Setenv("HOME", client)
	t.Setenv("SORTIE_SSH_KEY", "")
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("SORTIE_BACKEND", "")
	t.Setenv("SORTIE_PROVIDER", "")

	srv := sshtest.Start(t, client, server)

	// Extract the server's host key and delete known_hosts to prove pinned HostKey works end-to-end.
	khPath := filepath.Join(client, ".ssh", "known_hosts")
	khBytes, err := os.ReadFile(khPath)
	if err != nil {
		t.Fatal(err)
	}
	khFields := strings.Fields(string(khBytes))
	hostKey := khFields[1] + " " + khFields[2]
	if err := os.Remove(khPath); err != nil {
		t.Fatal(err)
	}

	stateFile := filepath.Join(t.TempDir(), "released")
	binDir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
  provision)
    cat >/dev/null
    printf '{"handle":"inst-42"}\n'
    printf '{"handle":"inst-42","addr":"` + srv.Addr + `","user":"tester","host_key":"` + hostKey + `"}\n'
    ;;
  status)
    if [ -f "` + stateFile + `" ]; then
      printf '{"status":"stopped"}\n'
    else
      printf '{"status":"running"}\n'
    fi
    ;;
  release)
    echo "$2" > "` + stateFile + `"
    ;;
  *)
    exit 2
    ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, backend.ProviderBinary("fake")), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	store := session.Store{Dir: filepath.Join(client, "state")}
	run := func(args ...string) (string, string, int) {
		var out, errBuf bytes.Buffer
		app := &App{Version: "test", Out: &out, Err: &errBuf, Store: store}
		code := app.exit(context.Background(), app.dispatch(context.Background(), args), nil)
		return out.String(), errBuf.String(), code
	}

	// doctor passes for provider
	out, errOut, code := run("-o", "json", "doctor", "--backend=provider", "--provider=fake", "--profile=shell")
	if code != 0 {
		t.Fatalf("doctor failed (code %d): out=%s err=%s", code, out, errOut)
	}

	// up --profile=shell --detach
	out, errOut, code = run("-o", "json", "up", "--backend=provider", "--provider=fake", "--provider-opt=size=small", "--profile=shell", "--detach")
	if code != 0 {
		t.Fatalf("up failed (code %d): out=%s err=%s", code, out, errOut)
	}
	var upDoc struct {
		ID      string `json:"id"`
		Backend string `json:"backend"`
		Profile string `json:"profile"`
	}
	if err := json.Unmarshal([]byte(out), &upDoc); err != nil {
		t.Fatalf("unmarshal up output %q: %v", out, err)
	}
	if upDoc.Backend != "provider" || upDoc.Profile != "shell" {
		t.Fatalf("unexpected up doc: %+v", upDoc)
	}

	// ssh one command via pinned host key
	out, errOut, code = run("ssh", upDoc.ID, "echo hello-from-provider")
	if code != 0 || strings.TrimSpace(out) != "hello-from-provider" {
		t.Fatalf("ssh failed (code %d): out=%q err=%q", code, out, errOut)
	}

	// status reports running
	out, errOut, code = run("-o", "json", "status", upDoc.ID)
	if code != 0 || !strings.Contains(out, `"machine": "running"`) && !strings.Contains(out, `"machine":"running"`) {
		t.Fatalf("status failed (code %d): out=%s err=%s", code, out, errOut)
	}

	// rm releases the VM through the provider binary
	out, errOut, code = run("-o", "json", "rm", upDoc.ID)
	if code != 0 {
		t.Fatalf("rm failed (code %d): out=%s err=%s", code, out, errOut)
	}
	rel, err := os.ReadFile(stateFile)
	if err != nil || strings.TrimSpace(string(rel)) != "inst-42" {
		t.Fatalf("provider release not called: %q (%v)", string(rel), err)
	}
}
