package textbound

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateBytesRuneSafe(t *testing.T) {
	t.Parallel()
	// 511 ASCII bytes + start of a 2-byte rune (é = 0xC3 0xA9): byte cut at
	// 512 lands between the two bytes. Result must be valid UTF-8 with no
	// manufactured U+FFFD.
	b := strings.Repeat("a", 511) + "é" + strings.Repeat("b", 100)
	got := TruncateBytes([]byte(b), 512)
	if !utf8.ValidString(got) {
		t.Errorf("truncated string is not valid UTF-8: %q", got[len(got)-5:])
	}
	if strings.ContainsRune(got, utf8.RuneError) {
		t.Errorf("truncation manufactured U+FFFD: %q", got[len(got)-5:])
	}
	if len(got) > 512 {
		t.Errorf("len = %d bytes, want <=512", len(got))
	}
	// Emoji (4-byte) straddling the cut.
	b2 := strings.Repeat("x", 510) + "😀😀"
	got2 := TruncateBytes([]byte(b2), 512)
	if !utf8.ValidString(got2) || strings.ContainsRune(got2, utf8.RuneError) {
		t.Errorf("emoji truncation invalid: %q", got2[len(got2)-5:])
	}
	// Short input untouched (modulo TrimSpace semantics of callers).
	if got := TruncateBytes([]byte("  héllo  "), 512); got != "héllo" {
		t.Errorf("short = %q", got)
	}
	// Exact boundary kept.
	e := strings.Repeat("é", 256) // 512 bytes exactly
	if got := TruncateBytes([]byte(e), 512); got != e {
		t.Errorf("exact boundary altered")
	}
}

func TestTruncateBytesStripsTerminalEscapes(t *testing.T) {
	t.Parallel()
	in := []byte("ok\x1b]8;;https://evil.example\x07click\x1b]8;;\x07\x1b[2J overwritten\rFAKE\nLOG\x1b[31mred\u202egnop\u202c")
	got := TruncateBytes(in, 512)
	for _, bad := range []string{"\x1b", "\r", "\n", "\x07", "\u202e", "\u202c"} {
		if strings.Contains(got, bad) {
			t.Errorf("kept control %q in %q", bad, got)
		}
	}
	if !strings.Contains(got, "click") || !utf8.ValidString(got) {
		t.Errorf("stripped = %q", got)
	}
	if got := TruncateBytes([]byte("a\tb"), 512); got != "a\tb" {
		t.Errorf("tab = %q", got)
	}
}
