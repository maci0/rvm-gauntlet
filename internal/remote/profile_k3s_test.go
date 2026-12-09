package remote

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// profileRun is one run of a profile script: its exit code, output, and the temp $HOME and
// session dir ($HOME/.sortie/sess1, the cwd) it ran with.
type profileRun struct {
	code           int
	stdout, stderr string
	home, d        string
}

// profileGuarded are the host tools a profile test must never reach: privilege, the real
// agents, the network, and package installs.
var profileGuarded = []string{"sudo", "k3s", "nomad", "curl", "apt-get"}

// profileTimeout bounds one script run, so a wedged script fails instead of hanging.
const profileTimeout = 30 * time.Second

// runProfile runs `bash <script> args...` (python3 for a .py script) from session dir
// $HOME/.sortie/sess1 with only env, HOME and PATH set, so no variable of the test process
// leaks in. PATH is stub (a test's own stubs), then guard stubs for profileGuarded that
// log and exit 99, then the host PATH; any guard hit fails the test.
func runProfile(t *testing.T, script, stub, home string, env, args []string) profileRun {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script test needs a POSIX shell")
	}
	interp := "bash"
	if strings.HasSuffix(script, ".py") {
		interp = "python3"
	}
	if _, err := exec.LookPath(interp); err != nil {
		t.Skipf("%s not on PATH", interp)
	}
	abs, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(home, ".sortie", "sess1")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	guards := map[string]string{}
	for _, name := range profileGuarded {
		guards[name] = "echo \"$0 $*\" >>\"$SORTIE_TEST_GUARD_LOG\"\nexit 99\n"
	}
	guard := stubDir(t, guards)
	guardLog := filepath.Join(guard, "guard.log")
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, interp, append([]string{abs}, args...)...)
	cmd.Dir = d
	path := guard + string(os.PathListSeparator) + os.Getenv("PATH")
	if stub != "" {
		path = stub + string(os.PathListSeparator) + path
	}
	cmd.Env = append([]string{"HOME=" + home, "PATH=" + path, "SORTIE_TEST_GUARD_LOG=" + guardLog}, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	r := profileRun{home: home, d: d}
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	default:
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatalf("%s did not finish within %v", script, profileTimeout)
	}
	if hits, err := os.ReadFile(guardLog); err == nil {
		t.Errorf("%s reached guarded host tools:\n%s", script, hits)
	}
	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

// stubDir writes executable shell stubs (name -> body) into a temp dir for PATH.
func stubDir(t *testing.T, stubs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// assertOnlySessionDir fails if the run left anything under $HOME besides the empty
// session dir it started with.
func assertOnlySessionDir(t *testing.T, r profileRun) {
	t.Helper()
	err := filepath.WalkDir(r.home, func(p string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch p {
		case r.home, filepath.Dir(r.d), r.d:
			return nil
		default:
			t.Errorf("profile created %s before failing", p)
			return nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// pinnedVersion reads NAME=value from a profile script, so tests follow a version bump.
func pinnedVersion(t *testing.T, script, name string) string {
	t.Helper()
	src, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^` + name + `=(\S+)$`).FindSubmatch(src)
	if m == nil {
		t.Fatalf("%s: no %s= line", script, name)
	}
	return string(m[1])
}

// seedBinary installs a fake tool at the profile's shared install path, so the script
// skips the download and execs the fake, which prints its argv.
func seedBinary(t *testing.T, home, tool, version string) {
	t.Helper()
	dir := filepath.Join(home, ".sortie", tool, version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\nprintf 'ARGV %s\\n' \"$*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestK3sProfileMissingVar(t *testing.T) {
	full := map[string]string{"K3S_URL": "https://10.0.0.1:6443", "K3S_TOKEN": "tok"}
	for _, missing := range []string{"K3S_URL", "K3S_TOKEN"} {
		t.Run(missing, func(t *testing.T) {
			var env []string
			for k, v := range full {
				if k != missing {
					env = append(env, k+"="+v)
				}
			}
			r := runProfile(t, "profile_k3s.sh", "", t.TempDir(), env, nil)
			if r.code != 2 {
				t.Fatalf("exit %d, want 2; stderr %q", r.code, r.stderr)
			}
			if want := "k3s profile: set " + missing + " in the env file\n"; r.stderr != want {
				t.Errorf("stderr %q, want %q", r.stderr, want)
			}
			assertOnlySessionDir(t, r)
		})
	}
}

func TestK3sProfileRejectsPlatform(t *testing.T) {
	for _, platform := range []string{"Linux aarch64", "Darwin x86_64"} {
		t.Run(platform, func(t *testing.T) {
			stub := stubDir(t, map[string]string{"uname": "echo '" + platform + "'\n"})
			r := runProfile(t, "profile_k3s.sh", stub, t.TempDir(), []string{"K3S_URL=https://10.0.0.1:6443", "K3S_TOKEN=tok"}, nil)
			if r.code != 1 || !strings.Contains(r.stderr, "this machine is "+platform+"; only Linux x86_64 is supported") {
				t.Fatalf("exit %d stderr %q, want 1 and the platform refusal", r.code, r.stderr)
			}
			assertOnlySessionDir(t, r)
		})
	}
}

// TestK3sProfileAgentArgs drives the script past the install step with a seeded fake k3s
// and checks the exec'd argv: the token travels only in a mode-600 file.
func TestK3sProfileAgentArgs(t *testing.T) {
	const token = "K10secret::server:abc"
	stub := stubDir(t, map[string]string{
		"uname": "echo 'Linux x86_64'\n",
		"sudo":  "[ \"$1\" = -n ] || exit 99\nshift\nexec \"$@\"\n",
	})
	version := pinnedVersion(t, "profile_k3s.sh", "K3S_VERSION")
	home := t.TempDir()
	seedBinary(t, home, "k3s", version)
	r := runProfile(t, "profile_k3s.sh", stub, home, []string{
		"K3S_URL=https://10.0.0.1:6443", "K3S_TOKEN=" + token,
		"NODE_IP=10.0.0.5", "NODE_NAME=w1",
		"NODE_LABELS=a=b,,c=d", "NODE_TAINTS=x=y:NoSchedule",
	}, []string{"--debug"})
	if r.code != 0 {
		t.Fatalf("exit %d stderr %q", r.code, r.stderr)
	}
	tokenFile := filepath.Join(r.d, "k3s.token")
	want := "ARGV agent --server=https://10.0.0.1:6443 --token-file=" + tokenFile +
		" --node-ip=10.0.0.5 --node-name=w1 --node-label=a=b --node-label=c=d" +
		" --node-taint=x=y:NoSchedule --debug\n"
	if !strings.HasSuffix(r.stdout, want) {
		t.Errorf("stdout %q, want suffix %q", r.stdout, want)
	}
	if strings.Contains(r.stdout+r.stderr, token) {
		t.Errorf("token leaked into output: %q %q", r.stdout, r.stderr)
	}
	fi, err := os.Stat(tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("token file mode %v, want 0600", fi.Mode().Perm())
	}
	if b, _ := os.ReadFile(tokenFile); string(b) != token+"\n" {
		t.Errorf("token file %q", b)
	}
}
