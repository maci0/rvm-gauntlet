package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// Commands whose help must print to stdout and return nil, not an error.
func TestSubcommandHelp(t *testing.T) {
	for _, cmd := range []string{"attach", "logs", "status", "pull", "ssh", "ls", "list", "version", "wait", "rm", "update", "upgrade", "doctor"} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), []string{cmd, "--help"}); err != nil {
			t.Errorf("%s --help: %v", cmd, err)
		}
		if app.Out.(*bytes.Buffer).Len() == 0 {
			t.Errorf("%s --help: nothing on stdout (stderr %q)", cmd, app.Err.(*bytes.Buffer).String())
		}
	}
	for _, cmd := range []string{"wait", "rm", "update"} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), []string{cmd, "-h"}); err != nil {
			t.Errorf("%s -h: %v", cmd, err)
		}
	}
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"doctor", "--rvm-help"}); err != nil {
		t.Errorf("doctor --rvm-help: %v", err)
	}
	if !strings.Contains(app.Out.(*bytes.Buffer).String(), "USAGE") {
		t.Errorf("doctor --rvm-help: want usage on stdout, got %q", app.Out.(*bytes.Buffer).String())
	}
}

// Bad flags and extra arguments are usage errors (exit 2 via Main), not exit 1.
func TestUsageErrors(t *testing.T) {
	cases := [][]string{
		{"wait", "--bogus"},
		{"wait", "--interval", "xyz", "someid"},
		{"wait", "--interval", "-1s", "someid"},
		{"wait", "--interval", "1m", "a", "b"},
		{"rm", "--bogus"},
		{"rm", "a", "b"},
		{"rm", "--all", "extra"},
		{"update", "--bogus"},
		{"update", "extra"},
		{"ls", "extra"},
		{"ls", "--bogus"},
		{"list", "--bogus"},
		{"version", "extra"},
		{"status", "a", "b"},
		{"attach", "a", "b"},
		{"doctor", "extra"},
		{"doctor", "--bogus"},
		{"--rvm-bogus"},
		{"--rvm-backend"},
		{"--rvm-detach=yes"},
		{"--rvm-host=box"},
		{"help", "boguscmd"},
	}
	for _, args := range cases {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), args)
		var uerr usageError
		if !errors.As(err, &uerr) {
			t.Errorf("%q: err = %v (%T), want usageError", args, err, err)
		}
	}
}

// doctor -h/--help must not run checks; --rvm-help likewise.
func TestDoctorHelpNoChecks(t *testing.T) {
	for _, args := range [][]string{{"doctor", "-h"}, {"doctor", "--help"}, {"doctor", "--rvm-help"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), args); err != nil {
			t.Errorf("%q: %v", args, err)
		}
		if strings.Contains(app.Out.(*bytes.Buffer).String(), "ok  ") {
			t.Errorf("%q printed checks:\n%s", args, app.Out.(*bytes.Buffer).String())
		}
	}
}
