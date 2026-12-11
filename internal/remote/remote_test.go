package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunScript runs run.sh with a stub gauntlet: flags arrive intact, sandbox and log flags are added,
// the exit status is recorded and a cloud VM is released.
func TestRunScript(t *testing.T) {
	t.Parallel()
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\necho \"$MICROAGENT_CONFIG\" > \"$HOME/cfg\"\nexit 3\n"
	vars := Vars{
		ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
		GitName: "O'Brien", GitEmail: "o@example.com", Cloud: true, Release: "~/.sortie-release",
		Args: []string{"-r", "it's quoted", "--x=$(touch pwned)", "a b"},
	}
	home, d := sessionHome(t, vars, stub, nil)
	if out, err := runRunScript(t, home, d); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(home, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	want := strings.Join(append(vars.Args, "--sandbox-write", home+"/.cache", "--log", d+"/run.log"), "\n") + "\n"
	if got := read("args"); got != want {
		t.Errorf("gauntlet args:\n%s\nwant:\n%s", got, want)
	}
	if got := read(".sortie/id1/exit-code"); got != "3\n" {
		t.Errorf("exit-code %q", got)
	}
	if got := read("cfg"); got != d+"/microagent.toml\n" {
		t.Errorf("MICROAGENT_CONFIG %q", got)
	}
	read(".sortie-release")
	if _, err := os.Stat(filepath.Join(home, "work", "pwned")); err == nil {
		t.Error("an argument was evaluated by the shell")
	}
}

func TestRunScriptKeepAndOwnLog(t *testing.T) {
	t.Parallel()
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id2", Dir: "~/.sortie/id2", Workdir: "~", Cloud: true, Keep: true, Release: "~/.sortie-release",
		Args: []string{"--no-sandbox", "--log=/x"}}
	home, d := sessionHome(t, vars, stub, nil)
	if out, err := runRunScript(t, home, d); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "args")); string(b) != "--no-sandbox\n--log=/x\n" {
		t.Errorf("args %q: --no-sandbox and --log should suppress the added flags", b)
	}
	if _, err := os.Stat(filepath.Join(home, ".sortie-release")); err == nil {
		t.Error("released a kept VM")
	}
}

func TestRunScriptSubcommand(t *testing.T) {
	t.Parallel()
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id3", Dir: "~/.sortie/id3", Workdir: "~", Release: "~/.sortie-release", Args: []string{"runs", "--json"}}
	home, d := sessionHome(t, vars, stub, nil)
	if out, err := runRunScript(t, home, d); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, "args")); string(b) != "runs\n--json\n" {
		t.Errorf("args %q: a subcommand gets no added flags", b)
	}
}

func TestPath(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"~/.sortie/x": `"$HOME"/'.sortie/x'`,
		"/workspace":  `'/workspace'`,
		"~/a'b":       `"$HOME"/'a'\''b'`,
		"~":           `"$HOME"`,
	} {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %s, want %s", in, got, want)
		}
	}
}

// TestRunScriptWaitsForReady: on a cloud VM, run.sh starts gauntlet only once the agent's ready file
// exists, shows its summary without control characters, and loads ~/.profile so tools the agent put on
// PATH are found. Without the file it gives up after READY_WAIT and starts gauntlet anyway.
func TestRunScriptWaitsForReady(t *testing.T) {
	t.Parallel()
	for _, ready := range []bool{true, false} {
		stub := "#!/bin/bash\ncommand -v mytool > \"$HOME/found\"\nexit 0\n"
		vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
			Cloud: true, Keep: true, Release: "~/.sortie-release", Ready: "~/.sortie-ready", ReadyWait: 2}
		files := map[string][]byte{
			"tools/mytool": []byte("#!/bin/sh\n"), ".profile": []byte("PATH=\"$HOME/tools:$PATH\"\n"),
		}
		if ready {
			files[".sortie-ready"] = []byte("installed go 1.27\x1b[2J and zig\n")
		}
		home, d := sessionHome(t, vars, stub, files)
		tools := filepath.Join(home, "tools")
		out, err := runRunScript(t, home, d, "SHELL=/bin/true")
		if err != nil {
			t.Fatalf("ready=%v: run.sh: %v\n%s", ready, err, out)
		}
		want := "no report from the agent"
		if ready {
			want = "installed go 1.27[2J and zig"
		}
		if !strings.Contains(string(out), want) || strings.Contains(string(out), "\x1b") {
			t.Errorf("ready=%v: output lacks %q or keeps an escape:\n%q", ready, want, out)
		}
		if found, err := os.ReadFile(filepath.Join(home, "found")); err != nil || !strings.Contains(string(found), tools) {
			t.Errorf("ready=%v: gauntlet did not run with ~/.profile's PATH: %q, %v", ready, found, err)
		}
	}
}

// TestRunScriptExportsSSHCommand: gauntlet sets GIT_SSH_COMMAND=ssh unless it is already set, which
// overrides the checkout's core.sshCommand and leaves the deploy key's sortie-github alias unresolvable,
// so every push fails. run.sh exports the checkout's command before starting gauntlet.
func TestRunScriptExportsSSHCommand(t *testing.T) {
	t.Parallel()
	stub := "#!/bin/bash\nprintf '%s' \"$GIT_SSH_COMMAND\" > \"$HOME/sshcmd\"\n"
	vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work", HaveKey: true}
	home, d := sessionHome(t, vars, stub, nil)
	work := filepath.Join(home, "work")
	sshCmd := "ssh -i " + d + "/deploy_key -o HostName=github.com"
	for _, args := range [][]string{{"init", "-q", work}, {"-C", work, "config", "core.sshCommand", sshCmd}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if out, err := runRunScript(t, home, d, "SHELL=/bin/true"); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(filepath.Join(home, "sshcmd")); string(got) != sshCmd {
		t.Errorf("gauntlet saw GIT_SSH_COMMAND %q, want %q", got, sshCmd)
	}
}

// TestRunScriptUTF8Locale: without a UTF-8 locale gauntlet's dashboard loses its non-ASCII glyphs;
// run.sh sets C.UTF-8 under C and leaves a UTF-8 locale it was given alone.
func TestRunScriptUTF8Locale(t *testing.T) {
	t.Parallel()
	for given, want := range map[string]string{"C": "C.UTF-8", "": "C.UTF-8", "de_DE.UTF-8": "de_DE.UTF-8"} {
		stub := "#!/bin/bash\nprintf '%s' \"${LC_ALL:-$LANG}\" > \"$HOME/locale\"\n"
		vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work"}
		home, d := sessionHome(t, vars, stub, nil)
		env := []string{"SHELL=/bin/true"}
		if given != "" {
			env = append(env, "LANG="+given)
		}
		if out, err := runRunScript(t, home, d, env...); err != nil {
			t.Fatalf("LANG=%q: run.sh: %v\n%s", given, err, out)
		}
		if got, _ := os.ReadFile(filepath.Join(home, "locale")); string(got) != want {
			t.Errorf("LANG=%q: gauntlet saw locale %q, want %q", given, got, want)
		}
	}
}
