package textbound

import (
	"strings"
	"testing"
)

// Snippet must strip the same bidi/format set TruncateBytes drops: an
// override-wrapped word reaching the terminal through Snippet alone spoofs
// the display just as it would through TruncateBytes.
func TestSnippetStripsBidiFormat(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"\u202e", "\u202c", "\u200b", "\ufeff", "\u00ad", "\u2066", "\u061c", "\u2060", "\u206a"} {
		got := Snippet("a" + r + "b")
		if strings.Contains(got, r) {
			t.Errorf("Snippet kept %U: %q", []rune(r)[0], got)
		}
		if got2 := TruncateBytes([]byte("a"+r+"b"), 512); strings.Contains(got2, r) {
			t.Errorf("TruncateBytes kept %U: %q", []rune(r)[0], got2)
		}
	}
	// Leading bidi becomes a visible U+FFFD (Snippet replaces, unlike
	// TruncateBytes which drops); the override itself must not survive.
	if got := Snippet("\u202eevil"); strings.Contains(got, "\u202e") || !strings.Contains(got, "evil") {
		t.Errorf("Snippet leading bidi = %q, want replacement + evil", got)
	}
	// CR is a control for Snippet too (was already, via isControl).
	if got := Snippet("a\rb"); strings.Contains(got, "\r") {
		t.Errorf("Snippet kept CR: %q", got)
	}
}

func TestLastLineCRLFAndANSI(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"{\"bcId\":\"abc\"}\r\n":                     "{\"bcId\":\"abc\"}",
		"noise\r\n{\"bcId\":\"abc\"}\r\n":            "{\"bcId\":\"abc\"}",
		"\x1b[32m{\"bcId\":\"abc\"}\x1b[0m\n":        "{\"bcId\":\"abc\"}",
		"\x1b]8;;https://evil\x07{\"bcId\":\"abc\"}": "{\"bcId\":\"abc\"}",
		"{\"bcId\":\"abc\"}\n\n":                     "{\"bcId\":\"abc\"}",
		"":                                           "",
		"  \n":                                       "",
	}
	for in, want := range cases {
		if got := LastLine(in); got != want {
			t.Errorf("LastLine(%q) = %q, want %q", in, got, want)
		}
	}
}
