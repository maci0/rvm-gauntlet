package backend

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// scripts/grok-approve-pod-route.sh approves a worker's assigned pod CIDR in Headscale. It runs on
// a control host, so each case stubs kubectl and docker on PATH: the tool probe must name a
// missing tool before the node read, and only an empty approved-routes list may be written.
func TestGrokApprovePodRouteScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is bash and the routing story is Linux")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not on PATH")
	}
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("jq not on PATH (the script needs it)")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "grok-approve-pod-route.sh"))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		tools   []string
		routes  string
		wantErr string
		wantOut string
		wantApp bool
		wantRC  int
	}{
		{
			name: "approves the assigned cidr", tools: []string{"kubectl", "docker"},
			routes:  `[{"id":"9","given_name":"worker-d","ip_addresses":["100.103.44.5"],"available_routes":["10.244.7.0/24"],"approved_routes":[]}]`,
			wantApp: true,
		},
		{
			name: "leaves an approved cidr alone", tools: []string{"kubectl", "docker"},
			routes:  `[{"id":"9","given_name":"worker-d","ip_addresses":["100.103.44.5"],"available_routes":["10.244.7.0/24"],"approved_routes":["10.244.7.0/24"]}]`,
			wantOut: "already serves 10.244.7.0/24",
		},
		{
			name: "refuses a node with other routes", tools: []string{"kubectl", "docker"},
			routes:  `[{"id":"9","given_name":"worker-d","ip_addresses":["100.103.44.5"],"available_routes":["10.244.7.0/24"],"approved_routes":["10.244.0.0/24"]}]`,
			wantErr: "other approved routes", wantRC: 1,
		},
		{
			name: "names a missing docker before reading the node", tools: []string{"kubectl"},
			routes:  `[{"id":"9","given_name":"worker-d","ip_addresses":["100.103.44.5"],"available_routes":["10.244.7.0/24"],"approved_routes":[]}]`,
			wantErr: "missing on this host: docker", wantRC: 1,
		},
		{
			name: "names a missing kubectl", tools: nil,
			routes:  `[]`,
			wantErr: "missing on this host: kubectl", wantRC: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			writeStub(t, filepath.Join(bin, "jq"), "#!/bin/sh\nexec "+jq+" \"$@\"\n")
			node := filepath.Join(dir, "node.json")
			writeStub(t, node, "{\"spec\":{\"podCIDR\":\"10.244.7.0/24\"},\"status\":{\"addresses\":[{\"type\":\"InternalIP\",\"address\":\"100.103.44.5\"}]}}\n")
			routes := filepath.Join(dir, "routes.json")
			writeStub(t, routes, tc.routes+"\n")
			read := filepath.Join(dir, "node-read")
			calls := filepath.Join(dir, "calls")
			for _, tool := range tc.tools {
				switch tool {
				case "kubectl":
					writeStub(t, filepath.Join(bin, tool), "#!/bin/sh\n: > \"$READ_MARK\"\nwhile IFS= read -r line; do printf '%s\\n' \"$line\"; done < \"$FIXTURE_NODE\"\n")
				case "docker":
					writeStub(t, filepath.Join(bin, tool), `#!/bin/sh
case "$*" in
  *approve-routes*) printf '%s\n' "$*" >> "$CALLS" ;;
  *list-routes*) while IFS= read -r line; do printf '%s\n' "$line"; done < "$FIXTURE_ROUTES" ;;
  *) exit 1 ;;
esac
`)
				default:
					t.Fatalf("no stub for %s", tool)
				}
			}

			cmd := exec.Command(bash, script, "headscale", "kubeconfig", "worker-d")
			cmd.Env = []string{
				"PATH=" + bin, "FIXTURE_NODE=" + node, "FIXTURE_ROUTES=" + routes,
				"READ_MARK=" + read, "CALLS=" + calls,
			}
			out, err := cmd.CombinedOutput()
			rc := 0
			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				rc = exit.ExitCode()
			} else if err != nil {
				t.Fatalf("run: %v: %s", err, out)
			}
			if rc != tc.wantRC {
				t.Errorf("exit %d, want %d: %s", rc, tc.wantRC, out)
			}
			if tc.wantErr != "" && !strings.Contains(string(out), tc.wantErr) {
				t.Errorf("output misses %q: %s", tc.wantErr, out)
			}
			if tc.wantOut != "" && !strings.Contains(string(out), tc.wantOut) {
				t.Errorf("output misses %q: %s", tc.wantOut, out)
			}
			approved, _ := os.ReadFile(calls)
			got := strings.TrimSpace(string(approved))
			switch {
			case tc.wantApp && !strings.Contains(got, "approve-routes --identifier 9 --routes 10.244.7.0/24"):
				t.Errorf("approve-routes not called with the assigned cidr: %q", got)
			case !tc.wantApp && got != "":
				t.Errorf("routes were changed: %q", got)
			}
			// The tool probe comes before the node read: a missing tool must not have
			// reached kubectl, or the failure reads as a bad node instead of an install.
			if _, err := os.Stat(read); err != nil && tc.wantApp {
				t.Errorf("kubectl never read the node: %v", err)
			}
			if _, err := os.Stat(read); err == nil && strings.HasPrefix(tc.wantErr, "missing on this host") {
				t.Errorf("kubectl ran before the tool probe failed")
			}
		})
	}
}

func writeStub(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(fmt.Errorf("write %s: %w", filepath.Base(path), err))
	}
}
