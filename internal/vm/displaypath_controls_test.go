package vm

import (
	"strings"
	"testing"
)

// DisplayPath pinned: a path component carrying terminal escapes, a bidi
// override, or a newline must not reach shareable doctor/bug-report output
// raw (the operator pastes it back into a terminal).
func TestDisplayPathStripsControls(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, p := range []string{
		"/tmp/x\x1b[31mEVIL",
		"/tmp/\u202eevil",
		"/tmp/a\nFAKE LOG",
		home + "/.ssh/id\x1b[2Jkey",
	} {
		got := DisplayPath(p)
		for _, bad := range []string{"\x1b", "\r", "\n", "\u202e"} {
			if strings.Contains(got, bad) {
				t.Errorf("DisplayPath(%q) = %q: kept control %q", p, got, bad)
			}
		}
		if strings.Contains(got, home) {
			t.Errorf("DisplayPath(%q) = %q: leaked home", p, got)
		}
	}
}
