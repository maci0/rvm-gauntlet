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
	d := filepath.Join(home, ".rvm", "id1")
	work := filepath.Join(home, "work")
	for _, p := range []string{filepath.Join(d, "bin"), work} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\necho \"$MICROAGENT_CONFIG\" > \"$HOME/cfg\"\nexit 3\n"
	vars := Vars{
		ID: "id1", Dir: "~/.rvm/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
		GitName: "O'Brien", GitEmail: "o@example.com", Cloud: true, Release: "~/.rvm-release",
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
	want := strings.Join(append(vars.Args, "--sandbox-write", home+"/.cache", "--log", d+"/gauntlet.log"), "\n") + "\n"
	if got := read("args"); got != want {
		t.Errorf("gauntlet args:\n%s\nwant:\n%s", got, want)
	}
	if got := read(".rvm/id1/exit-code"); got != "3\n" {
		t.Errorf("exit-code %q", got)
	}
	if got := read("cfg"); got != d+"/microagent.toml\n" {
		t.Errorf("MICROAGENT_CONFIG %q", got)
	}
	read(".rvm-release")
	if _, err := os.Stat(filepath.Join(work, "pwned")); err == nil {
		t.Error("an argument was evaluated by the shell")
	}
}

func TestRunScriptKeepAndOwnLog(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".rvm", "id2")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id2", Dir: "~/.rvm/id2", Workdir: "~", Cloud: true, Keep: true, Release: "~/.rvm-release",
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
	if _, err := os.Stat(filepath.Join(home, ".rvm-release")); err == nil {
		t.Error("released a kept VM")
	}
}

func TestRunScriptSubcommand(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".rvm", "id3")
	if err := os.MkdirAll(filepath.Join(d, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/bash\nprintf '%s\\n' \"$@\" > \"$HOME/args\"\n"
	vars := Vars{ID: "id3", Dir: "~/.rvm/id3", Workdir: "~", Release: "~/.rvm-release", Args: []string{"runs", "--json"}}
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
		"~/.rvm/x":   `"$HOME"/'.rvm/x'`,
		"/workspace": `'/workspace'`,
		"~/a'b":      `"$HOME"/'a'\''b'`,
		"~":          `"$HOME"`,
	} {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %s, want %s", in, got, want)
		}
	}
}
