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
	if !strings.Contains(app.Out.(*bytes.Buffer).String(), "Usage: rvm-gauntlet doctor") {
		t.Errorf("doctor --rvm-help: want usage on stdout, got %q", app.Out.(*bytes.Buffer).String())
	}
	// Top-level single-dash spellings: -help helps, -version prints.
	for _, args := range [][]string{{"-help"}, {"-version"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
		if args[0] == "-version" && app.Out.(*bytes.Buffer).String() != "rvm-gauntlet test\n" {
			t.Errorf("-version: stdout = %q, want version line", app.Out.(*bytes.Buffer).String())
		}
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
		if _, ok := errors.AsType[usageError](err); !ok {
			t.Errorf("%q: err = %v (%T), want usageError", args, err, err)
		}
	}
}

// doctor -h/--help must not run checks; --rvm-help likewise.
func TestDoctorHelpNoChecks(t *testing.T) {
	// Single-dash -help (Go flag spelling) helps on hand-parsed commands too.
	for _, args := range [][]string{{"doctor", "-help"}, {"ls", "-help"}, {"attach", "-help"}, {"ssh", "-help"}, {"version", "-help"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
		if app.Out.(*bytes.Buffer).Len() == 0 {
			t.Errorf("%v: nothing on stdout", args)
		}
	}
	// Help after --rvm-* flags on doctor; a -h after "--" stays an operand.
	for _, args := range [][]string{{"doctor", "--rvm-backend=ssh", "-h"}, {"doctor", "--rvm-backend=ssh", "--help"}, {"doctor", "--rvm-backend=ssh", "-help"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
		if app.Out.(*bytes.Buffer).Len() == 0 {
			t.Errorf("%v: nothing on stdout", args)
		}
	}
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"doctor", "--", "--help"}); err == nil {
		t.Error("doctor -- --help: want usage error, got nil")
	}
	// An ssh remote command's -h is remote data, never local help.
	app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"ssh", "echo", "-h"}); err == nil {
		t.Error("ssh echo -h: want resolve error, got nil")
	}
	if strings.Contains(app.Out.(*bytes.Buffer).String(), "Usage:") {
		t.Errorf("ssh echo -h: printed local help instead of running the remote command")
	}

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

// Flag-parse errors print once, not twice (Main must not repeat parseFlagsErr output).
func TestFlagParseErrorPrintedOnce(t *testing.T) {
	for _, cmd := range []string{"wait", "rm", "update"} {
		out, errb := &bytes.Buffer{}, &bytes.Buffer{}
		app := &App{Version: "test", Out: out, Err: errb, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), []string{cmd, "--bogus"})
		if _, ok := errors.AsType[usageError](err); !ok {
			t.Fatalf("%s --bogus: err = %v, want usageError", cmd, err)
		}
		if n := strings.Count(errb.String(), "flag provided but not defined"); n != 1 {
			t.Errorf("%s --bogus: flag error printed %d times", cmd, n)
		}
		if out.Len() != 0 {
			t.Errorf("%s --bogus: stdout not empty", cmd)
		}
	}
}

// Every per-command help path prints the same header and a Usage line on stdout.
func TestPerCommandHelpConsistent(t *testing.T) {
	cmds := []string{"attach", "logs", "status", "pull", "ssh", "wait", "ls", "list", "rm", "doctor", "update", "upgrade", "version"}
	for _, cmd := range cmds {
		for _, args := range [][]string{{cmd, "--help"}, {cmd, "-h"}, {"help", cmd}} {
			app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
			if err := app.dispatch(context.Background(), args); err != nil {
				t.Errorf("%v: %v", args, err)
				continue
			}
			out := app.Out.(*bytes.Buffer).String()
			if !strings.HasPrefix(out, "rvm-gauntlet: run gauntlet") || !strings.Contains(out, "Usage: rvm-gauntlet ") {
				t.Errorf("%v: help prefix wrong", args)
			}
			if app.Err.(*bytes.Buffer).Len() != 0 {
				t.Errorf("%v: stderr not empty", args)
			}
		}
	}
}

// Long flags render --name in FlagSet help (PrintDefaults' -name reads as a
// different flag), one-letter -c stays single-dash, in help and error usage.
func TestFlagHelpDoubleDash(t *testing.T) {
	for _, cmd := range []string{"wait", "rm", "update"} {
		for _, args := range [][]string{{cmd, "--help"}, {cmd, "--bogus"}} {
			out, errb := &bytes.Buffer{}, &bytes.Buffer{}
			app := &App{Version: "test", Out: out, Err: errb, Store: session.Store{Dir: t.TempDir()}}
			_ = app.dispatch(context.Background(), args)
			text := out.String() + errb.String()
			for _, bad := range []string{"\n  -interval", "\n  -force", "\n  -all", "\n  -check"} {
				if strings.Contains(text, bad) {
					t.Errorf("%v: single-dash long flag in usage:\n%s", args, text)
				}
			}
		}
	}
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"update", "--help"}); err != nil {
		t.Fatal(err)
	}
	if out := app.Out.(*bytes.Buffer).String(); !strings.Contains(out, "\n  -c\t") || !strings.Contains(out, "\n  --check") {
		t.Errorf("update --help: want -c and --check, got:\n%s", out)
	}
	app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"ssh", "--bogus"})
	var uerr usageError
	if !errors.As(err, &uerr) || !strings.Contains(uerr.msg, "(see rvm-gauntlet ssh --help)") {
		t.Errorf("ssh --bogus: err = %v, want see-help usage error", err)
	}
	for _, args := range [][]string{{"rm", "--all", "x"}, {"rm", "--all", "bad!"}} {
		app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err = app.dispatch(context.Background(), args)
		if !errors.As(err, &uerr) || !strings.Contains(uerr.msg, "not both") {
			t.Errorf("%v: err = %v, want not-both usage error", args, err)
		}
	}
}

// Every command and flag line with a description on it starts that description
// in the same column as its section's first line.
func TestHelpColumnsAlign(t *testing.T) {
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	app.help()
	want := map[string]int{}
	for line := range strings.SplitSeq(app.Out.(*bytes.Buffer).String(), "\n") {
		var section string
		switch {
		case strings.HasPrefix(line, "  rvm-gauntlet "):
			section = "usage"
		case strings.HasPrefix(line, "  --rvm-"):
			section = "flags"
		default:
			continue
		}
		gap := strings.Index(line[2:], "  ")
		if gap < 0 {
			continue // the name alone; its description is on the next line
		}
		col := 2 + gap + len(line[2+gap:]) - len(strings.TrimLeft(line[2+gap:], " "))
		if first, ok := want[section]; !ok {
			want[section] = col
		} else if col != first {
			t.Errorf("description at column %d, want %d: %q", col, first, line)
		}
	}
	if len(want) != 2 {
		t.Fatalf("found sections %v, want usage and flags", want)
	}
}

// A subcommand spelled as a flag is a usage error, never a launch with it as a
// gauntlet flag; gauntlet's own --list passes through.
func TestDashedCommandIsUsageError(t *testing.T) {
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"--rm", "20261207-132529"})
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(err.Error(), "rvm-gauntlet rm") {
		t.Fatalf("--rm ID: got %v, want a usage error naming rvm-gauntlet rm", err)
	}
	if _, ok := dashedCommand("--list"); ok {
		t.Error("--list is a gauntlet flag and must reach gauntlet")
	}
}

// A mistyped --rvm- flag is a usage error naming the right one: passed on, gauntlet
// refused it only after the machine was up and its dependencies were installed.
func TestRvmFlagTypoIsUsageError(t *testing.T) {
	for _, args := range [][]string{
		{"--revm-message=install foo", "-r", "doc"},
		{"--rvm-mesage", "x"},
		{"-rvm-detach"},
	} {
		_, err := parseRunFlags(args)
		var ue usageError
		if !errors.As(err, &ue) || !strings.Contains(err.Error(), "did you mean --rvm-") {
			t.Errorf("%v: got %v, want a usage error suggesting an --rvm- flag", args, err)
		}
	}
	for _, args := range [][]string{{"--reviews", "doc"}, {"-r", "doc", "--once"}, {"--push"}, {"--yolo", "--jobs", "4"}} {
		if _, err := parseRunFlags(args); err != nil {
			t.Errorf("%v: gauntlet flags must pass through, got %v", args, err)
		}
	}
}

// Every help spelling the FlagSet commands treat as ErrHelp (-h, --h,
// -help, --help, each with an optional "=value" the flag package
// discards) shows help on stdout with exit 0 on every command, top-level
// included -- except the top-level "=value" forms, which are a usage
// error (exit 2), never a forwarded launch flag. Near-miss spellings
// (--he, --helpfoo) are not help anywhere.
func TestHelpSpellingsUniform(t *testing.T) {
	for _, tok := range []string{"-h", "--h", "-help", "--help", "-h=x", "--h=x", "-help=x", "--help=x"} {
		for _, cmd := range []string{"attach", "logs", "status", "pull", "ssh", "ls", "list", "doctor", "version", "wait", "rm", "update", "upgrade"} {
			app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
			if err := app.dispatch(context.Background(), []string{cmd, tok}); err != nil {
				t.Errorf("%s %s: err = %v, want help (nil)", cmd, tok, err)
			}
			want := "Usage: rvm-gauntlet " + cmd
			if cmd == "upgrade" {
				want = "Usage: rvm-gauntlet update"
			}
			if !strings.Contains(app.Out.(*bytes.Buffer).String(), want) {
				t.Errorf("%s %s: want usage on stdout, got %q (stderr %q)", cmd, tok, app.Out.(*bytes.Buffer).String(), app.Err.(*bytes.Buffer).String())
			}
			if app.Err.(*bytes.Buffer).Len() != 0 {
				t.Errorf("%s %s: stderr not empty: %q", cmd, tok, app.Err.(*bytes.Buffer).String())
			}
		}
	}
	for _, tok := range []string{"-h", "--h", "-help", "--help"} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), []string{tok}); err != nil {
			t.Errorf("%s: err = %v, want help (nil)", tok, err)
		}
		if app.Out.(*bytes.Buffer).Len() == 0 || app.Err.(*bytes.Buffer).Len() != 0 {
			t.Errorf("%s: want help on stdout only", tok)
		}
		app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), []string{tok, "ls"}); err != nil {
			t.Errorf("%s ls: err = %v, want ls help (nil)", tok, err)
		}
		if !strings.Contains(app.Out.(*bytes.Buffer).String(), "Usage: rvm-gauntlet ls") {
			t.Errorf("%s ls: want ls usage on stdout, got %q", tok, app.Out.(*bytes.Buffer).String())
		}
	}
	for _, args := range [][]string{{"--help=x"}, {"--h=x"}, {"-help=x"}, {"-h=x"}, {"--help=x", "ls"}, {"--version=x"}, {"-version=x"}, {"--version="}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), args)
		var ue usageError
		if !errors.As(err, &ue) || !strings.Contains(ue.msg, "takes no value") {
			t.Errorf("%v: err = %v, want usage error takes-no-value", args, err)
		}
		if app.Out.(*bytes.Buffer).Len() != 0 {
			t.Errorf("%v: stdout not empty", args)
		}
	}
	for _, args := range [][]string{{"ls", "--he"}, {"ls", "--helpfoo"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), args)
		if _, ok := errors.AsType[usageError](err); !ok {
			t.Errorf("%v: err = %v, want usageError", args, err)
		}
	}
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"status", "--h=x=y"}); err != nil {
		t.Errorf("status --h=x=y: err = %v, want help (nil)", err)
	}
	// `--help CMD extra` reaches the help case via the --help spelling:
	// its usage error names help, not "--help". A doctor gauntlet-flag
	// operand gets the same see-help pointer a bad flag gets elsewhere.
	for _, args := range [][]string{{"--help", "ls", "extra"}, {"help", "x", "y"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), args)
		var ue usageError
		if !errors.As(err, &ue) || ue.msg != "help expects at most one command" {
			t.Errorf("%v: err = %v, want help expects-at-most-one usage error", args, err)
		}
	}
	app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"doctor", "--bogus"})
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(ue.msg, "(see rvm-gauntlet doctor --help)") {
		t.Errorf("doctor --bogus: err = %v, want see-help usage error", err)
	}
	if app.Out.(*bytes.Buffer).Len() != 0 {
		t.Errorf("doctor --bogus: stdout not empty (checks ran)")
	}
}

// doctor starts nothing, so a launch-only --rvm-message must be refused
// like --rvm-detach/--rvm-keep, not accepted silently.
func TestDoctorRejectsRvmMessage(t *testing.T) {
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"doctor", "--rvm-message=install foo"})
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(ue.msg, "--rvm-message") {
		t.Errorf("doctor --rvm-message: err = %v, want usage error naming --rvm-message", err)
	}
	if app.Out.(*bytes.Buffer).Len() != 0 {
		t.Errorf("doctor --rvm-message: stdout not empty (checks ran)")
	}
}
