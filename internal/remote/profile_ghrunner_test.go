package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	ghURL   = "GH_RUNNER_URL=https://github.com/o/r"
	ghToken = "GH_RUNNER_TOKEN=AAATOKEN123"
)

func TestGHRunnerProfileRejectsInput(t *testing.T) {
	for name, tc := range map[string]struct {
		env  []string
		want string
	}{
		"no url":     {[]string{ghToken}, "ghrunner profile: set GH_RUNNER_URL in the env file\n"},
		"no token":   {[]string{ghURL}, "ghrunner profile: set GH_RUNNER_TOKEN in the env file\n"},
		"bad url":    {[]string{"GH_RUNNER_URL=https://evil.example/o", ghToken}, "ghrunner profile: GH_RUNNER_URL must be https://github.com/OWNER[/REPO]\n"},
		"bad token":  {[]string{ghURL, "GH_RUNNER_TOKEN=a b"}, "ghrunner profile: GH_RUNNER_TOKEN has a character outside [A-Za-z0-9_]\n"},
		"bad labels": {[]string{ghURL, ghToken, "GH_RUNNER_LABELS=a;b"}, "ghrunner profile: GH_RUNNER_LABELS has a character outside [A-Za-z0-9_.,-]\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := runProfile(t, "profile_ghrunner.sh", "", t.TempDir(), tc.env, nil)
			if r.code != 2 || r.stderr != tc.want {
				t.Fatalf("exit %d stderr %q, want 2 and %q", r.code, r.stderr, tc.want)
			}
			if strings.Contains(r.stdout+r.stderr, "AAATOKEN123") {
				t.Fatal("profile logged the token")
			}
			assertOnlySessionDir(t, r)
		})
	}
}

// TestGHRunnerProfileRun drives the script with stub sudo, runuser and podman: the container gets
// the token on stdin only, and labels, name and ARGS reach config.sh.
func TestGHRunnerProfileRun(t *testing.T) {
	machineOnly(t)
	stub := bashStubDir(t, map[string]string{
		"id":      `case "$*" in "-u") echo 1000 ;; "-u sortie-runner") echo 1001 ;; *) exit 0 ;; esac` + "\n",
		"uname":   "echo 'Linux x86_64'\n",
		"crun":    "exit 0\n",
		"grep":    "exit 0\n",
		"getent":  "echo 'sortie-runner:x:1001:1001::/home/sortie-runner:/usr/sbin/nologin'\n",
		"sudo":    "[ \"$1\" = -n ] || exit 99\nshift\n[ \"$1\" = install ] && exit 0\nexec \"$@\"\n",
		"runuser": "shift 3\nexec \"$@\"\n",
		// env -C / -i ...: keep PATH so the podman stub is found.
		"env": "while [ \"${1:0:1}\" = - ] || [[ $1 == *=* ]]; do [ \"$1\" = -C ] && shift; shift; done\nexec \"$@\"\n",
		"podman": `[ "$1" = run ] || exit 0
printf 'ARGV %s\n' "$*" >"$HOME/argv"
cat >"$HOME/stdin"
`,
	})
	// The podman guard sits behind the stub dir, so only the stub above runs.
	home := t.TempDir()
	r := runProfile(t, "profile_ghrunner.sh", stub, home, []string{ghURL, ghToken, "GH_RUNNER_LABELS=gpu,big"}, []string{"--runnergroup", "ci"})
	if r.code != 0 {
		t.Fatalf("exit %d stderr %q", r.code, r.stderr)
	}
	argv, err := os.ReadFile(filepath.Join(home, "argv"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(argv), "AAATOKEN123") {
		t.Error("token on podman's argv")
	}
	for _, want := range []string{"--runtime crun", "--name sortie-sess1", "https://github.com/o/r sortie-sess1 sortie,gpu,big --runnergroup ci"} {
		if !strings.Contains(string(argv), want) {
			t.Errorf("argv %q lacks %q", argv, want)
		}
	}
	if b, err := os.ReadFile(filepath.Join(home, "stdin")); err != nil || string(b) != "AAATOKEN123\n" {
		t.Errorf("stdin %q (err %v), want the token", b, err)
	}
}
