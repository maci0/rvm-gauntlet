package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/vm"
)

// TestGauntletEnvFile: up validates a gauntlet --env-file before any machine starts; install
// uploads it mode 600 over SSH and run.sh exports it into gauntlet's environment, verbatim. No
// value reaches gauntlet's argv, a remote command line, or sortie's output.
func TestGauntletEnvFile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("runs run.sh, a machine script; machines run Linux (bash 4.4+)")
	}
	f := newFixture(t)
	work := t.TempDir()
	t.Chdir(f.local)
	git(t, f.local, "remote", "set-url", "origin", "https://github.com/o/repo.git") // prepare checks a GitHub origin; the upstream ref stays local
	write := func(name, body string, mode os.FileMode) string {
		t.Helper()
		p := filepath.Join(work, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const secret = "s3cr3t"
	bad := write("bad.env", "OTEL_EXPORTER_OTLP_HEADERS="+secret+"\nnot an assignment\n", 0o600)
	err := f.run("up", "--env-file="+bad, "--detach", "--backend=ssh", "--host=tester@"+f.s.Addr)
	if err == nil || !strings.Contains(err.Error(), "line 2 is not NAME=VALUE") || strings.Contains(err.Error(), secret) {
		t.Fatalf("up with a malformed gauntlet env file: %v", err)
	}
	if conns := f.srv.Conns(); conns != 0 {
		t.Fatalf("a rejected env file reached the machine: %d connections", conns)
	}

	headers := "authorization=Bearer " + secret + " $(touch pwned) 'q' \"$HOME\""
	env := "# otel\nOTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example:4318\nOTEL_EXPORTER_OTLP_HEADERS=" + headers + "\nD=/nowhere\nPATH=/usr/bin:/bin\n"
	stub := "#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > \"$HOME/gauntlet-args\"\nenv > \"$HOME/gauntlet-env\"\n"
	sum := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		return hex.EncodeToString(h[:])
	}
	g := write("gauntlet", stub, 0o755)
	cfg := write("microagent.toml", "", 0o600)
	be, err := backend.New("ssh", map[string]string{"host": "tester@" + f.s.Addr})
	if err != nil {
		t.Fatal(err)
	}
	l := &launch{
		flags: runFlags{envFile: write("otel.env", env, 0o600)}, backend: be, microagentConfig: cfg,
		gauntlet: g, gauntletSum: sum(g), micro: g, mSum: sum(g),
	}
	if err := l.readEnvFile(); err != nil {
		t.Fatal(err)
	}
	s := *f.s
	s.ID, s.Workdir, s.Args = "1207-130000", "~", []string{"version"}
	ctx := context.Background()
	v, err := vm.Dial(ctx, connOf(&s))
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	if err := f.app.install(ctx, v, &s, l, nil); err != nil {
		t.Fatalf("install: %v\n%s", err, f.err)
	}
	var out strings.Builder
	if err := v.RunCtx(ctx, "bash "+remote.Path(sessionDirPath(&s)+"/run.sh"), nil, &out, &out); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out.String())
	}

	d := filepath.Join(f.srv.Home, ".sortie", s.ID)
	if st, err := os.Stat(filepath.Join(d, "env")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("env file on the machine: %v, %v; want mode 600", st, err)
	}
	read := func(p string) string {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("%v\nrun.sh output:\n%s", err, out.String())
		}
		return string(b)
	}
	got := read(filepath.Join(f.srv.Home, "gauntlet-env"))
	for _, want := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.example:4318\n", "OTEL_EXPORTER_OTLP_HEADERS=" + headers + "\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("gauntlet's environment lacks %q:\n%s", want, got)
		}
	}
	if args := read(filepath.Join(f.srv.Home, "gauntlet-args")); args != filepath.Join(d, "bin", "gauntlet")+"\nversion\n" {
		t.Errorf("gauntlet argv %q; want $D/bin/gauntlet version (an env key D or PATH must not change what runs)", args)
	}
	if _, err := os.Stat(filepath.Join(f.srv.Home, "pwned")); !os.IsNotExist(err) {
		t.Error("an env value was run as shell code")
	}
	for _, c := range f.srv.Commands() {
		if strings.Contains(c, secret) || strings.Contains(c, "otel.example") {
			t.Errorf("remote command carries an env value: %q", c)
		}
	}
	for name, text := range map[string]string{"stdout": f.out.String(), "stderr": f.err.String(), "run.sh output": out.String()} {
		if strings.Contains(text, secret) {
			t.Errorf("%s carries an env value: %q", name, text)
		}
	}
}
