package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

func TestParseRunFlagsEdges(t *testing.T) {
	t.Setenv("RVM_BACKEND", "")
	f, err := parseRunFlags([]string{"--rvm-host", "me@box", "--rvm-backend=ssh"})
	if err != nil || f.host != "me@box" || f.backend != "ssh" {
		t.Errorf("space-valued flags: %+v, %v", f, err)
	}
	f, err = parseRunFlags([]string{"--rvm-help"})
	if err != nil || !f.help {
		t.Errorf("--rvm-help: %+v, %v", f, err)
	}
	// Empty/blank --rvm-backend= and --rvm-host= are usage errors (README: blank flag value is an
	// error, not the default), as are missing values; --rvm-backend= is already pinned in
	// TestParseRunFlags, the rest belong here.
	for _, bad := range [][]string{
		{"--rvm-host"},     // missing value at end
		{"--rvm-keep=x"},   // boolean with value
		{"--rvm-backend="}, // blank value is an error (documented in README/CHANGELOG); only an empty env value counts as unset, never falls back to the default
		{"--rvm-host="},    // blank value is an error, never falls back to the default
		{"--rvm-host=box", "--rvm-backend=agy"},
	} {
		if _, err := parseRunFlags(bad); err == nil {
			t.Errorf("parseRunFlags(%q) succeeded", bad)
		}
	}
	// --rvm- after gauntlet flags still parsed (anywhere on the line)
	f, err = parseRunFlags([]string{"-j", "2", "--rvm-detach", "--push"})
	if err != nil || !f.detach || strings.Join(f.gauntlet, " ") != "-j 2 --push" {
		t.Errorf("mid-line rvm flag: %+v, %v", f, err)
	}
}

func TestDoctorRejectsGauntletFlagsAndUnknownBackend(t *testing.T) {
	app := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.doctor(context.Background(), []string{"-j", "2"}); err == nil || !strings.Contains(err.Error(), "only --rvm-") {
		t.Errorf("doctor with gauntlet flag = %v", err)
	}
	if err := app.doctor(context.Background(), []string{"--rvm-bogus"}); err == nil {
		t.Error("doctor with unknown rvm flag succeeded")
	}
}

func TestDoctorReportsFailuresWithoutRepo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Stub gh like newFixture: doctor resolves a token via the gh CLI,
	// and the real gh can burn the 30s tokenTimeout probing the host
	// keyring under a temp HOME.
	ghStub := filepath.Join(home, "bin")
	if err := os.MkdirAll(ghStub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ghStub, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ghStub+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("RVM_BACKEND", "")
	// no key, no microagent config, no token, outside a repo (warn only): doctor must exit 1 via exitCode
	dir := t.TempDir()
	prev, _ := os.Getwd()
	defer func() { _ = os.Chdir(prev) }()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.doctor(context.Background(), []string{"--rvm-backend=nosuch"})
	var code exitCode
	if !errors.As(err, &code) || code != 1 {
		t.Errorf("doctor err = %v, want exitCode(1); out:\n%s", err, out.String())
	}
	for _, want := range []string{"FAIL", "backend:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if kept, err := replaceFileAt(src, dst, time.Time{}); err != nil || !kept {
		t.Fatalf("replaceFile = kept %v, err %v; want kept=true, err=nil", kept, err)
	}
	b, err := os.ReadFile(dst)
	if err != nil || string(b) != "new-binary" {
		t.Errorf("replaced dst = %q, %v", b, err)
	}
	fi, _ := os.Stat(dst)
	if fi.Mode().Perm() != 0o755 {
		t.Errorf("replaced mode = %o, want 755", fi.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".rvm-gauntlet-update-") {
			t.Errorf("temp update file left behind: %s", e.Name())
		}
	}
	if _, err := replaceFileAt(filepath.Join(dir, "missing"), dst, time.Time{}); err == nil {
		t.Error("replaceFile from a missing source succeeded")
	}
	if b, _ := os.ReadFile(dst); string(b) != "new-binary" {
		t.Errorf("failed replace clobbered dst: %q", b)
	}
}

func TestBackendForAndDirs(t *testing.T) {
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Transport: session.TransportSSH, Addr: "box:2222", User: "me"}
	b, err := backendFor(s)
	if err != nil {
		t.Fatal(err)
	}
	if b.Cloud() {
		t.Error("ssh backendFor reports cloud")
	}
	// recorded empty user -> host without @ still parses
	s2 := &session.Session{ID: "1207-150000", Backend: "ssh", Transport: session.TransportSSH, Addr: "box:22"}
	if _, err := backendFor(s2); err != nil {
		t.Errorf("backendFor ssh without user: %v", err)
	}
	// unknown recorded backend is an error, never a silent fallback
	if _, err := backendFor(&session.Session{Backend: "nosuch"}); err == nil {
		t.Error("backendFor unknown backend succeeded")
	}
	if got := sessionDirPath(s); got != "~/.rvm/1207-150000" {
		t.Errorf("sessionDirPath = %q", got)
	}
	if got := tmuxTarget(s); got != "'=rvm-1207-150000'" {
		t.Errorf("tmuxTarget = %q", got)
	}
}

func TestDispatchVersionHelpAndListEmpty(t *testing.T) {
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{Version: "v1.2.3", Out: out, Err: errb, Store: session.Store{Dir: filepath.Join(t.TempDir(), "none")}}
	if err := app.dispatch(context.Background(), []string{"version"}); err != nil || out.String() != "rvm-gauntlet v1.2.3\n" {
		t.Errorf("version = %v, %q", err, out.String())
	}
	out.Reset()
	if err := app.dispatch(context.Background(), []string{"--help"}); err != nil || !strings.Contains(out.String(), "rvm-gauntlet update") {
		t.Errorf("help = %v, %q", err, out.String())
	}
	out.Reset()
	errb.Reset()
	if err := app.dispatch(context.Background(), []string{"ls"}); err != nil || !strings.Contains(out.String(), "no sessions") || errb.Len() != 0 {
		t.Errorf("ls empty = %v err=%q out=%q", err, errb.String(), out.String())
	}
	// withSession rejects two IDs
	st := session.Store{Dir: t.TempDir()}
	if err := st.Save(&session.Session{ID: "1207-150000", Backend: "ssh", Created: time.Now()}); err != nil {
		t.Fatal(err)
	}
	app2 := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: st}
	if err := app2.dispatch(context.Background(), []string{"status", "a", "b"}); err == nil || !strings.Contains(err.Error(), "at most one") {
		t.Errorf("status with two IDs = %v", err)
	}
}

func TestCacheDirAndMicroagentConfig(t *testing.T) {
	t.Setenv("MICROAGENT_CONFIG", "/somewhere/custom.toml")
	if got := microagentConfig(); got != "/somewhere/custom.toml" {
		t.Errorf("microagentConfig env = %q", got)
	}
	t.Setenv("MICROAGENT_CONFIG", "")
	if got := microagentConfig(); !strings.HasSuffix(got, filepath.Join(".microagent", "config.toml")) {
		t.Errorf("microagentConfig default = %q", got)
	}
	// Path env: ASCII trim only (like RVM_SSH_KEY). A leading NBSP is a
	// real path character, not padding: trimming it would silently
	// point at the different file past it.
	t.Setenv("MICROAGENT_CONFIG", "\u00a0/somewhere/custom.toml")
	if got := microagentConfig(); got != "\u00a0/somewhere/custom.toml" {
		t.Errorf("microagentConfig NBSP-led = %q, want the NBSP kept", got)
	}
	t.Setenv("MICROAGENT_CONFIG", "  /somewhere/custom.toml ")
	if got := microagentConfig(); got != "/somewhere/custom.toml" {
		t.Errorf("microagentConfig ASCII-padded = %q, want trimmed", got)
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	d, err := cacheDir()
	if err != nil || !strings.HasSuffix(d, "rvm-gauntlet") {
		t.Errorf("cacheDir = %q, %v", d, err)
	}
}

func TestWipeCmdCloudVsLocal(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	local := wipeCmd(s, false)
	// qSessionDir renders the session dir remote.Quoted ("$HOME"/'.rvm/1207-150000'), never a
	// bare ~/.rvm/... (an unquoted ~ would not expand mid-word in every shell), and the
	// cloud suffix is raw ~/.rvm-release appended after it.
	if strings.Contains(local, ".rvm-release") || !strings.Contains(local, `"$HOME"/'.rvm/1207-150000'`) {
		t.Errorf("local wipe = %q", local)
	}
	cloud := wipeCmd(s, true)
	if !strings.Contains(cloud, "touch ~/.rvm-release && sync") {
		t.Errorf("cloud wipe = %q", cloud)
	}
}
