package textbound

import (
	"strings"
	"testing"
)

// U+2028/U+2029 are line/paragraph separators: interior ones forge a second
// log line exactly like LF, so SingleLine/Snippet/TruncateBytes must not
// keep them (TrimSpace only handled the ends). Invisible Mn/Lo fillers
// (U+034F, U+115F, U+17B4) and variation selectors likewise vanish in
// display and must not survive peer-text sanitizers.
func TestSeparatorsAndInvisibleDropped(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"\u2028", "\u2029", "\u034f", "\u115f", "\u1160", "\u17b4", "\u17b5", "\ufe00", "\ufe0f", "\U000e0100"} {
		if got := SingleLine("ok" + r + "FAKE"); strings.Contains(got, r) {
			t.Errorf("SingleLine kept %U: %q", []rune(r)[0], got)
		}
		if got := Snippet("ok" + r + "FAKE"); strings.Contains(got, r) {
			t.Errorf("Snippet kept %U: %q", []rune(r)[0], got)
		}
		if got := TruncateBytes([]byte("ok"+r+"FAKE"), 512); strings.Contains(got, r) {
			t.Errorf("TruncateBytes kept %U: %q", []rune(r)[0], got)
		}
	}
	// LastLine must skip format-only tail lines (TrimSpace alone kept them,
	// shadowing the real JSON line above).
	if got := LastLine("{\"a\":1}\n\u200b\n"); got != `{"a":1}` {
		t.Errorf("LastLine format tail = %q, want JSON above", got)
	}
	if got := LastLine("{\"a\":1}\n\u034f\n"); got != `{"a\":1}` && got != `{"a":1}` {
		t.Errorf("LastLine U+034F tail = %q, want JSON above", got)
	}
}
