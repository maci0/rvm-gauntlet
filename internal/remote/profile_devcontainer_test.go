package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevContainerProfileUsesLocalDockerAndWorkspace(t *testing.T) {
	home := t.TempDir()
	workspace := filepath.Join(home, ".sortie", "sess1")
	stub := stubDir(t, map[string]string{
		"docker": `[ "${DOCKER_CONTEXT+x}" = '' ] &&
[ "$DOCKER_HOST" = unix:///var/run/docker.sock ] &&
[ "$*" = info ] &&
[ "${FAIL_DOCKER:-}" = '' ]`,
		"devcontainer": `[ "${DOCKER_CONTEXT+x}" = '' ] &&
[ "$DOCKER_HOST" = unix:///var/run/docker.sock ] &&
[ "$#" = 3 ] && [ "$1 $2" = 'up --workspace-folder' ] &&
[ "$3" = "$PWD" ] || exit 99
echo 'workspace started'
exit 7`,
	})
	env := []string{"DOCKER_CONTEXT=elsewhere", "DOCKER_HOST=tcp://remote:2375"}
	r := runProfile(t, "profile_devcontainer.sh", stub, home, env, nil)
	if r.code != 1 || !strings.Contains(r.stderr, "configuration") {
		t.Fatalf("missing config: %+v", r)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".devcontainer.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	r = runProfile(t, "profile_devcontainer.sh", stub, home, append(env, "FAIL_DOCKER=1"), nil)
	if r.code != 1 || !strings.Contains(r.stderr, "local socket") || r.stdout != "" {
		t.Fatalf("unavailable Docker: %+v", r)
	}
	r = runProfile(t, "profile_devcontainer.sh", stub, home, env, nil)
	if r.code != 7 || !strings.Contains(r.stdout, "workspace started") {
		t.Fatalf("devcontainer profile: %+v", r)
	}
}
