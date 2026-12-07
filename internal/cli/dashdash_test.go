// Leading "--" ends flag parsing for the hand-parsed commands too, like
// flag.FlagSet (wait/rm/update): what follows is a positional, never a flag
// or help. A bare "-" is a positional (bad ID), never a flag.
package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

func TestDoubleDashTerminator(t *testing.T) {
	for _, args := range [][]string{{"ls", "--"}, {"version", "--"}, {"help", "--"}} {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		if err := app.dispatch(context.Background(), args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"ls", "--", "--help"}, "takes no arguments"},
		{[]string{"ls", "--", "--bogus"}, "takes no arguments"},
		{[]string{"attach", "--", "--help"}, "invalid session id"},
		{[]string{"version", "--", "--help"}, "takes no arguments"},
		{[]string{"help", "--", "--bogus"}, "unknown command"},
		{[]string{"attach", "-"}, "invalid session id"},
		{[]string{"status", "-"}, "invalid session id"},
		{[]string{"ls", "-"}, "takes no arguments"},
		{[]string{"version", "-"}, "takes no arguments"},
		{[]string{"help", "-"}, "unknown command"},
	}
	for _, tc := range cases {
		app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
		err := app.dispatch(context.Background(), tc.args)
		var uerr usageError
		if !errors.As(err, &uerr) || !strings.Contains(uerr.msg, tc.want) {
			t.Errorf("%v: err = %v, want usage error containing %q", tc.args, err, tc.want)
		}
	}
	app := &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	if err := app.dispatch(context.Background(), []string{"help", "--", "ls"}); err != nil {
		t.Errorf("help -- ls: %v", err)
	}
	if !strings.Contains(app.Out.(*bytes.Buffer).String(), "Usage: rvm-gauntlet ls") {
		t.Errorf("help -- ls: want ls usage, got %q", app.Out.(*bytes.Buffer).String())
	}
	app = &App{Version: "test", Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.dispatch(context.Background(), []string{"ssh", "--", "-x"})
	if _, ok := errors.AsType[usageError](err); ok {
		t.Errorf("ssh -- -x: err = %v, want non-usage (flag forced to command)", err)
	}
}
