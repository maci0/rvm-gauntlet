package remote

import (
	"strings"
	"testing"
)

func TestContainerProfilesDiscoverable(t *testing.T) {
	for _, name := range []string{"docker", "buildkit", "devcontainer"} {
		if script, ok := ProfileScript(name); !ok || len(script) == 0 {
			t.Errorf("missing embedded %s profile", name)
		}
	}
}

func TestDockerProfileReusesLocalDaemon(t *testing.T) {
	stub := stubDir(t, map[string]string{
		"sudo":    "[ \"$1\" = -n ] || exit 99\nshift\nexec \"$@\"",
		"dockerd": "exit 99",
		"service": "exit 99",
		"docker": `[ "${DOCKER_CONTEXT+x}" = '' ] || exit 99
[ "$1 $2 $3" = '--host unix:///var/run/docker.sock info' ] || exit 99
[ "$#" -eq 3 ] || echo 'Docker ready'`,
	})
	r := runProfile(t, "profile_docker.sh", stub, t.TempDir(), []string{"DOCKER_CONTEXT=elsewhere"}, nil)
	if r.code != 0 || !strings.Contains(r.stdout, "Docker ready") {
		t.Fatalf("docker profile = %d, %q, %q", r.code, r.stdout, r.stderr)
	}
	r = runProfile(t, "profile_docker.sh", stub, t.TempDir(), nil, []string{"unexpected"})
	if r.code != 2 || !strings.Contains(r.stderr, "usage:") {
		t.Fatalf("unexpected argument: %+v", r)
	}
}
