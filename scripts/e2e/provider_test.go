//go:build linux

package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/session"
	"golang.org/x/crypto/ssh"
)

func TestLocalProvider(t *testing.T) {
	if os.Getenv("SORTIE_PROVIDER_E2E") != "1" {
		t.Skip("run scripts/e2e/provider.sh to opt in")
	}
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal("tmux is required")
	}
	binary := filepath.Join(t.TempDir(), "sortie")
	build := exec.CommandContext(t.Context(), "go", "build", "-mod=readonly", "-o", binary, "./cmd/sortie")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build sortie: %v\n%s", err, out)
	}

	for _, scenario := range []string{"lifecycle", "early_handle_rollback"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFixture(t, binary, tmux)
			knownHosts := filepath.Join(f.client, ".ssh", "known_hosts")
			_, hostKey, _ := strings.Cut(strings.TrimSpace(string(read(t, knownHosts))), " ")
			if err := os.Remove(knownHosts); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(f.work, "bin", "sortie-provider-loopback"), []byte(`#!/bin/sh
set -eu
cd "$PROVIDER_FIXTURE"
printf '%s\n' "$*" >> calls
case "$1" in
    provision)
        cat > request.json
        printf '%s\n' '{"handle":"loopback-machine"}'
        cat response.json
        ;;
    status)
        printf '%s\n' '{"status":"running"}'
        ;;
    release) ;;
    *) exit 2 ;;
esac
`), 0700)
			f.env = append(f.env, "PROVIDER_FIXTURE="+f.work)
			var response []byte
			if scenario == "lifecycle" {
				endpoint, err := json.Marshal(map[string]string{
					"addr": f.proxy.addr, "user": "fixture", "host_key": hostKey,
				})
				if err != nil {
					t.Fatal(err)
				}
				response = append(endpoint, '\n')
			}
			write(t, filepath.Join(f.work, "response.json"), response, 0600)
			write(t, filepath.Join(f.work, "worker.sh"), []byte("#!/bin/sh\nset -eu\nprintf '%s\\n' provider-ready > \"$HOME/provider-ready\"\n"), 0700)
			out, stderr, code := f.cli(t, "-o", "json", "run", "--backend=provider", "--provider=loopback",
				"--provider-opt=region=west", "--provider-opt=region=east", "-d", "./worker.sh")

			if _, err := os.Stat(filepath.Join(f.work, "request.json")); err != nil {
				t.Fatalf("provider request missing: %v (exit %d)\n%s%s", err, code, out, stderr)
			}
			var request struct {
				Protocol  int
				SessionID string `json:"session_id"`
				PubKey    string
				Options   map[string][]string
			}
			if err := json.Unmarshal(read(t, filepath.Join(f.work, "request.json")), &request); err != nil {
				t.Fatal(err)
			}
			key, err := ssh.ParsePrivateKey(read(t, filepath.Join(f.client, ".ssh", "id_ed25519")))
			if err != nil {
				t.Fatal(err)
			}
			if request.Protocol != 1 || !session.ValidID(request.SessionID) ||
				strings.TrimSpace(request.PubKey) != strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))) ||
				len(request.Options) != 1 || !slices.Equal(request.Options["region"], []string{"west", "east"}) {
				t.Fatalf("unexpected provider request: %+v", request)
			}

			wantCalls := "provision\nrelease loopback-machine\n"
			if scenario == "lifecycle" {
				var result struct{ ID string }
				if err := json.Unmarshal(out, &result); code != 0 || err != nil || result.ID != request.SessionID {
					t.Fatalf("provider launch: exit %d, decode %v\n%s%s", code, err, out, stderr)
				}
				f.expect(t, 0, "wait", "--interval=100ms", result.ID)
				status := f.expect(t, 0, "-o", "json", "status", result.ID)
				var state struct{ Machine, Run string }
				if err := json.Unmarshal(status, &state); err != nil || state.Machine != "running" || state.Run != "exited 0" {
					t.Fatalf("provider status: %s (%v)", status, err)
				}
				marker := f.expect(t, 0, "exec", result.ID, "--", "cat", filepath.Join(f.server, "provider-ready"))
				if string(marker) != "provider-ready\n" {
					t.Fatalf("remote workload marker: %q", marker)
				}
				f.expect(t, 0, "rm", result.ID)
				wantCalls = "provision\nstatus loopback-machine\nrelease loopback-machine\n"
			} else if code == 0 || !bytes.Contains(append(out, stderr...), []byte("response omitted addr")) || f.daemon.Conns() != 0 {
				t.Fatalf("expected rollback before SSH: exit %d\n%s%s", code, out, stderr)
			}
			if got := string(read(t, filepath.Join(f.work, "calls"))); got != wantCalls {
				t.Fatalf("provider calls = %q, want %q", got, wantCalls)
			}
			absent(t, filepath.Join(f.work, "state", "sortie", request.SessionID+".json"))
			absent(t, filepath.Join(f.server, ".sortie", request.SessionID))
		})
	}
}
