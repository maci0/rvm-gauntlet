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
	if err == nil || !strings.Contains(err.Error(), `unknown backend "bogus"`) {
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
