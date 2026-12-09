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
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id1")
	work := filepath.Join(home, "work")
	for _, p := range []string{filepath.Join(d, "bin"), work} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\necho \"$MICROAGENT_CONFIG\" > \"$HOME/cfg\"\nexit 3\n"
	vars := Vars{
		ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
		GitName: "O'Brien", GitEmail: "o@example.com", Cloud: true, Release: "~/.sortie-release",
		Args: []string{"-r", "it's quoted", "--x=$(touch pwned)", "a b"},
	}
	for name, body := range map[string][]byte{
		"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render(),
	} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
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
	if _, err := os.Stat(filepath.Join(work, "pwned")); err == nil {
		t.Error("an argument was evaluated by the shell")
	}
}

func TestRunScriptKeepAndOwnLog(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id2")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id2", Dir: "~/.sortie/id2", Workdir: "~", Cloud: true, Keep: true, Release: "~/.sortie-release",
		Args: []string{"--no-sandbox", "--log=/x"}}
	for name, body := range map[string][]byte{"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render()} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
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
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id3")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id3", Dir: "~/.sortie/id3", Workdir: "~", Release: "~/.sortie-release", Args: []string{"runs", "--json"}}
	for name, body := range map[string][]byte{"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render()} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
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
		home := t.TempDir()
		d := filepath.Join(home, ".sortie", "id1")
		tools := filepath.Join(home, "tools")
		for _, p := range []string{filepath.Join(d, "bin"), filepath.Join(home, "work"), tools} {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		stub := "#!/bin/bash\ncommand -v mytool > \"$HOME/found\"\nexit 0\n"
		vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
			Cloud: true, Keep: true, Release: "~/.sortie-release", Ready: "~/.sortie-ready", ReadyWait: 2}
		files := map[string][]byte{
			".sortie/id1/bin/gauntlet": []byte(stub), ".sortie/id1/run.sh": Run(), ".sortie/id1/vars": vars.Render(),
			"tools/mytool": []byte("#!/bin/sh\n"), ".profile": []byte("PATH=\"$HOME/tools:$PATH\"\n"),
		}
		if ready {
			files[".sortie-ready"] = []byte("installed go 1.27\x1b[2J and zig\n")
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(home, name), body, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SHELL=/bin/true"}
		out, err := cmd.CombinedOutput()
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
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id1")
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	sshCmd := "ssh -i " + d + "/deploy_key -o HostName=github.com"
	for _, args := range [][]string{{"init", "-q", work}, {"-C", work, "config", "core.sshCommand", sshCmd}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	stub := "#!/bin/bash\nprintf '%s' \"$GIT_SSH_COMMAND\" > \"$HOME/sshcmd\"\n"
	vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work", HaveKey: true}
	for name, body := range map[string][]byte{"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render()} {
		if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SHELL=/bin/true"}
	if out, err := cmd.CombinedOutput(); err != nil {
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
		home := t.TempDir()
		d := filepath.Join(home, ".sortie", "id1")
		for _, p := range []string{filepath.Join(d, "bin"), filepath.Join(home, "work")} {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		stub := "#!/bin/bash\nprintf '%s' \"${LC_ALL:-$LANG}\" > \"$HOME/locale\"\n"
		vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work"}
		for name, body := range map[string][]byte{"bin/gauntlet": []byte(stub), "run.sh": Run(), "vars": vars.Render()} {
			if err := os.WriteFile(filepath.Join(d, name), body, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SHELL=/bin/true"}
		if given != "" {
			cmd.Env = append(cmd.Env, "LANG="+given)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("LANG=%q: run.sh: %v\n%s", given, err, out)
		}
		if got, _ := os.ReadFile(filepath.Join(home, "locale")); string(got) != want {
			t.Errorf("LANG=%q: gauntlet saw locale %q, want %q", given, got, want)
		}
	}
}
