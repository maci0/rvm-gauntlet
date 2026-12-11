package textbound

import (
	"strings"
	"testing"
)

func TestSingleLineCollapsesControlsAndNewlines(t *testing.T) {
	t.Parallel()
	got := SingleLine("first\x1b[31mred\nFAKE LOG line\u202egnop\u202c")
	for _, bad := range []string{"\x1b", "\r", "\n", "\u202e", "\u202c"} {
		if strings.Contains(got, bad) {
			t.Errorf("kept control %q in %q", bad, got)
		}
	}
	if !strings.Contains(got, "first") || !strings.Contains(got, "FAKE LOG line") {
		t.Errorf("single line = %q, want content kept", got)
	}
	if got := SingleLine("\n  trimmed  \n"); got != "trimmed" {
		t.Errorf("edge newlines = %q, want trimmed", got)
	}
	if got := SingleLine("a\tb"); got != "a\tb" {
		t.Errorf("tab = %q, want tab kept", got)
	}
	for in, want := range map[string]string{
		"": "", "  padded  ": "padded", "no newline": "no newline", "one\ntwo": "one two",
		"\nedge\n": "edge", "cr\rhere": "cr\ufffdhere", "sep\u2028keeps": "sep\ufffdkeeps",
		"zwj\u200djoin": "zwj\ufffdjoin", "\u00a0nbsp\u00a0": "nbsp", "abc\ndef": "abc def",
	} {
		if got := SingleLine(in); got != want {
			t.Errorf("SingleLine(%q) = %q, want %q", in, got, want)
		}
	}
}
