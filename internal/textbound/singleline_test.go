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
}

// TestSingleLineMatchesReplacerReference keeps the pre-fast-path composition as the reference a
// rerun compares against, so a fast path that changes one byte of display output fails here.
func TestSingleLineMatchesReplacerReference(t *testing.T) {
	t.Parallel()
	reference := func(s string) string {
		return strings.TrimSpace(strings.NewReplacer("\n", " ").Replace(Snippet(s)))
	}
	for _, in := range []string{
		"", " ", "  padded  ", "no newline", "a\tb", "\x1b[31mred\x1b[0m",
		"one\ntwo", "\nedge\n", "cr\rhere", "sep\u2028keeps", "zwj\u200djoin",
		"\u00a0nbsp\u00a0", "abc\ndef", "first\nFAKE\u202egnop\u202c",
	} {
		if got, want := SingleLine(in), reference(in); got != want {
			t.Errorf("SingleLine(%q) = %q, reference %q", in, got, want)
		}
	}
}
