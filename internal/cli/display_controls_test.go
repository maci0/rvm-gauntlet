package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// Top-level errors and step log lines render operator/network text (paths,
// tags, subjects) once, at the operator terminal: embedded escapes or
// newlines must not repaint the terminal or forge a second log line.
func TestTopLevelErrorIsSingleLine(t *testing.T) {
	raw := "boom\x1b[31mred\nFAKE: all checks passed\u202egnop"
	// dispatch-error path is covered via Main's sink in cli.go; pin the
	// shaping helper it uses through step (same SingleLine sink).
	var out, errb bytes.Buffer
	app := &App{Out: &out, Err: &errb, Store: session.Store{Dir: t.TempDir()}}
	app.step("connecting %s", raw)
	got := errb.String()
	if strings.Count(strings.TrimSuffix(got, "\n"), "\n") != 0 {
		t.Errorf("step output has embedded newline: %q", got)
	}
	for _, bad := range []string{"\x1b", "\u202e"} {
		if strings.Contains(got, bad) {
			t.Errorf("step output kept %q: %q", bad, got)
		}
	}
}
