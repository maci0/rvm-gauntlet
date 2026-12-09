package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestScriptProfileSSH launches a custom profile on the ssh backend and drives it through wait and
// rm: arguments after -- and the env file reach the script, its output lands in run.log, its exit
// status is wait's, and rm saves the log and wipes the session directory.
func TestScriptProfileSSH(t *testing.T) {
	f := newFixture(t)
	work := t.TempDir()
	t.Chdir(work)
	// tmux stub: runs the new session's command to completion instead of touching the host's tmux
	// server, and reports no session, so launch.sh starts the run once.
	bin := filepath.Join(work, "bin")
	tmux := "#!/bin/sh\ncase $1 in new-session) for a; do last=$a; done; exec sh -c \"$last\" ;; esac\nexit 1\n"
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(tmux), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SHELL", "/bin/true") // launch.sh ends in the login shell; end it at once
	script := filepath.Join(work, "join.sh")
	body := "#!/bin/sh\nprintf '%s|' \"$@\" \"$GREETING\" \"$D\" > out\necho profile ran\nexit 4\n"
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "env"), []byte("# join\nGREETING=hi there=x\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.run("--rvm-profile-file=join.sh", "--rvm-env-file=env", "--rvm-detach", "--rvm-backend=ssh", "--rvm-host=tester@"+f.s.Addr, "--", "a b", "c"); err != nil {
		t.Fatalf("launch: %v\n%s", err, f.err)
	}
	all, err := f.app.Store.List()
	if err != nil || len(all) != 2 || all[0].Profile != "custom" || all[0].Workdir != "" || all[0].DeployKeyID != 0 {
		t.Fatalf("sessions = %+v, err = %v", all, err)
	}
	id := all[0].ID
	d := filepath.Join(filepath.Dir(f.remoteD), id)
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(d, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// $D is unset in the profile's env: the env file cannot shadow launch.sh's variables, and the
	// vars file is not exported.
	if got := read("out"); got != "a b|c|hi there=x||" {
		t.Errorf("profile saw %q", got)
	}
	if got := read("exit-code"); got != "4\n" {
		t.Errorf("exit-code %q", got)
	}
	if !strings.Contains(read("run.log"), "profile ran") {
		t.Errorf("run.log %q", read("run.log"))
	}
	if st, err := os.Stat(filepath.Join(d, "env")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("env file: %v, %v", st, err)
	}
	var code exitCode
	if err := f.run("wait", id); !errors.As(err, &code) || code != 4 {
		t.Fatalf("wait: %v", err)
	}
	if err := f.run("rm", id); err != nil || f.app.Store.Exists(id) {
		t.Fatalf("rm: %v\n%s", err, f.err)
	}
	if b, err := os.ReadFile(filepath.Join(f.app.Store.Dir, "logs", id+".log")); err != nil || !strings.Contains(string(b), "profile ran") {
		t.Errorf("saved log %q: %v", b, err)
	}
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Errorf("session dir not wiped: %v", err)
	}
}

func TestCheckEnvFile(t *testing.T) {
	for in, ok := range map[string]bool{
		"":                      true,
		"A=1\n# c\n\nB_2=x=y\n": true,
		"_A=\n":                 true,
		"A=1\r\n":               false,
		"A\n":                   false,
		"1A=x\n":                false,
		" A=x\n":                false,
		"A-B=x\n":               false,
		"A=x\x00\n":             false,
	} {
		err := checkEnvFile([]byte(in))
		if (err == nil) != ok {
			t.Errorf("checkEnvFile(%q) = %v", in, err)
		}
		if err != nil && strings.Contains(err.Error(), "x") && strings.Contains(in, "=x") {
			t.Errorf("checkEnvFile(%q) error leaks a value: %v", in, err)
		}
	}
}

func TestProfileFlagErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--rvm-profile=nope"}, "unknown --rvm-profile"},
		{[]string{"--rvm-profile=custom"}, "unknown --rvm-profile"},
		{[]string{"--rvm-profile=k3s", "--rvm-profile-file=x"}, "exclusive"},
		{[]string{"--rvm-profile=shell", "--", "x"}, "takes no arguments"},
		{[]string{"--rvm-env-file=e"}, "for script profiles"},
		{[]string{"--rvm-profile=shell", "--rvm-image=alpine"}, "for script profiles"},
		{[]string{"--rvm-profile=k3s", "--rvm-image=-v/:/x"}, "container image"},
	} {
		_, err := parseRunFlags(tc.args)
		var uerr usageError
		if !errors.As(err, &uerr) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("parseRunFlags(%q) = %v, want usage error with %q", tc.args, err, tc.want)
		}
	}
	f, err := parseRunFlags([]string{"--rvm-profile=gauntlet"})
	if err != nil || f.profile != "" {
		t.Errorf("--rvm-profile=gauntlet: %+v, %v", f, err)
	}
}
