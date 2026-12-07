package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// A typo'd RVM_BACKEND is a configuration error: run() must name it before
// the terminal check, so a detached-less launch in a non-terminal reports
// the backend, not "attaching needs a terminal".
func TestRunRejectsUnknownBackendBeforeTerminalCheck(t *testing.T) {
	t.Setenv("RVM_BACKEND", "bogus")
	app := &App{Out: os.Stdout, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.run(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "unknown backend") || strings.Contains(err.Error(), "bogus") {
		t.Errorf("run with bogus RVM_BACKEND = %v, want unknown-backend naming", err)
	}
	if _, ok := errors.AsType[usageError](err); !ok {
		t.Errorf("run bogus backend err = %T, want usageError (exit 2)", err)
	}
}

// MICROAGENT_CONFIG naming a directory passed prepare's Stat check and only
// failed at install, after a machine was provisioned. It must fail at
// prepare, with the same words doctor reports.
func TestMicroagentConfigMustBeRegularFile(t *testing.T) {
	dir := t.TempDir()
	if err := checkMicroagentConfig(dir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("checkMicroagentConfig(dir) = %v, want not-a-regular-file refusal", err)
	}
	cfg := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfg, []byte("# cfg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkMicroagentConfig(cfg); err != nil {
		t.Errorf("checkMicroagentConfig(file) = %v, want nil", err)
	}
	if err := checkMicroagentConfig(filepath.Join(dir, "missing.toml")); err == nil || !strings.Contains(err.Error(), "microagent config at") {
		t.Errorf("checkMicroagentConfig(missing) = %v, want missing-config error", err)
	}
	if err := checkMicroagentConfig("relative/config.toml"); err == nil || !strings.Contains(err.Error(), "relative") {
		t.Errorf("checkMicroagentConfig(relative) = %v, want relative refusal", err)
	}
	// An unreadable regular file passed Stat and failed only at install
	// (after provisioning): it must fail here too. Root ignores mode bits,
	// so only pin this where the open actually refuses.
	if err := os.Chmod(cfg, 0o000); err != nil {
		t.Fatal(err)
	}
	if f, oerr := os.Open(cfg); oerr == nil {
		_ = f.Close()
	} else if err := checkMicroagentConfig(cfg); err == nil || !strings.Contains(err.Error(), "microagent config at") {
		t.Errorf("checkMicroagentConfig(unreadable) = %v, want unreadable refusal", err)
	}
	if err := os.Chmod(cfg, 0o600); err != nil {
		t.Fatal(err)
	}
}

// doctor's promise is "check local prerequisites ... without starting
// anything": a relative XDG_CACHE_HOME makes every launch and update fail
// at cacheDir(), so doctor must FAIL that line instead of passing silently.
func TestDoctorReportsCacheDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "unused")
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(home, "state")}}

	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	_ = app.doctor(context.Background(), nil)
	if !strings.Contains(out.String(), "FAIL  release cache dir") || !strings.Contains(out.String(), "relative") {
		t.Errorf("doctor with relative XDG_CACHE_HOME lacks cache FAIL line:\n%s", out)
	}

	out.Reset()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	_ = app.doctor(context.Background(), nil)
	if !strings.Contains(out.String(), "ok    release cache dir") {
		t.Errorf("doctor with absolute XDG_CACHE_HOME lacks cache ok line:\n%s", out)
	}
}

// A relative XDG_STATE_HOME silently sent sessions to the home fallback
// store while the operator configured a custom location: store-backed
// commands from a default-env App must refuse at dispatch, help/version
// stay usable, and doctor reports the FAIL line instead of refusing.
func TestStateDirRelativeFailsDispatchAndDoctorReports(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "unused")
	t.Setenv("XDG_STATE_HOME", "relstate")
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.DefaultStore(), storeFromEnv: true}

	if err := app.dispatch(context.Background(), []string{"ls"}); err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("dispatch ls with relative XDG_STATE_HOME = %v, want refusal", err)
	}
	if err := app.dispatch(context.Background(), []string{"--help"}); err != nil {
		t.Errorf("dispatch --help with relative XDG_STATE_HOME = %v, want nil", err)
	}
	// update reads no session state (only the cache dir, checked inside
	// update itself), so a relative XDG_STATE_HOME must not block it:
	// dispatch reaching update's own error (no token/network here) rather
	// than the state refusal is the pin — any error naming XDG_STATE_HOME
	// is the refusal above leaking through.
	if err := app.dispatch(context.Background(), []string{"update", "--check"}); err != nil && strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("dispatch update with relative XDG_STATE_HOME = %v, want no state refusal", err)
	}
	out.Reset()
	_ = app.doctor(context.Background(), nil)
	if !strings.Contains(out.String(), "FAIL  session state dir") || !strings.Contains(out.String(), "relative") {
		t.Errorf("doctor with relative XDG_STATE_HOME lacks state FAIL line:\n%s", out)
	}
}

// A relative RVM_SSH_KEY resolved against the cwd: the same command from
// another directory read a different key. doctor must FAIL the key line
// with the relative refusal for both cloud and ssh backends.
func TestDoctorReportsRelativeSSHKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "unused")
	t.Setenv("RVM_SSH_KEY", "relkey")
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(home, "state")}}
	_ = app.doctor(context.Background(), []string{"--rvm-backend=ssh", "--rvm-host=localhost"})
	if !strings.Contains(out.String(), "FAIL  SSH key") || !strings.Contains(out.String(), "RVM_SSH_KEY is relative") {
		t.Errorf("doctor with relative RVM_SSH_KEY lacks key FAIL line:\n%s", out)
	}
}

// A relative SSH_AUTH_SOCK dialed cwd-relative, unlike every sibling
// path env: doctor must FAIL the key line for the ssh backend, while
// cloud backends ignore the agent socket entirely.
func TestDoctorReportsRelativeAgentSock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "unused")
	t.Setenv("SSH_AUTH_SOCK", "rel.sock")
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(home, "state")}}
	_ = app.doctor(context.Background(), []string{"--rvm-backend=ssh", "--rvm-host=localhost"})
	if !strings.Contains(out.String(), "FAIL  SSH key") || !strings.Contains(out.String(), "SSH_AUTH_SOCK is relative") {
		t.Errorf("doctor ssh with relative SSH_AUTH_SOCK lacks key FAIL line:\n%s", out)
	}
	out.Reset()
	_ = app.doctor(context.Background(), []string{"--rvm-backend=grok"})
	if strings.Contains(out.String(), "SSH_AUTH_SOCK is relative") {
		t.Errorf("doctor grok must ignore SSH_AUTH_SOCK:\n%s", out)
	}
}
