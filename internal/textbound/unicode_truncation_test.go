package textbound

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A byte cut inside a grapheme cluster stranded the base half: 511*"a" +
// "e"+U+0301 (NFD é) at max 512 kept a bare "e", displaying a different
// letter than the input. The incomplete cluster is dropped whole.
func TestTruncateBytesDropsSplitGrapheme(t *testing.T) {
	t.Parallel()
	got := TruncateBytes([]byte(strings.Repeat("a", 511)+"e\u0301"+"b"), 512)
	if !utf8.ValidString(got) || strings.HasSuffix(got, "e") {
		t.Errorf("split NFD cluster kept base: suffix %q in %q", got[max(0, len(got)-3):], got)
	}
	// Complete cluster inside the cap is kept (NFD é wholly under 512:
	// 509 + 1 + 2 bytes), and a bare "e" with nothing following it in
	// the input (no mark after the cut) is a complete cluster too.
	full := strings.Repeat("a", 509) + "e\u0301"
	if got := TruncateBytes([]byte(full), 512); got != full {
		t.Errorf("complete cluster under cap altered: %q", got)
	}
	bare := strings.Repeat("a", 511) + "e" + strings.Repeat("b", 10)
	if got := TruncateBytes([]byte(bare), 512); got != strings.Repeat("a", 511)+"e" {
		t.Errorf("bare complete cluster at cut dropped: %q", got)
	}
	// Flag split: one regional indicator of a pair at the cut is dropped.
	flag := strings.Repeat("a", 508) + "\U0001f1eb\U0001f1f7" // 508 + 4 + 4 bytes
	if got := TruncateBytes([]byte(flag), 512); !utf8.ValidString(got) || strings.Contains(got, "\U0001f1eb") {
		t.Errorf("split flag kept lone regional indicator: %q", got)
	}
	// Skin-tone modifier stranded from its base emoji is dropped.
	if got := TruncateBytes([]byte(strings.Repeat("a", 508)+"\U0001f44d\U0001f3fd"), 512); strings.Contains(got, "\U0001f3fd") {
		t.Errorf("stranded skin-tone modifier kept: %q", got)
	}
}

// Snippet on invalid UTF-8 passed bytes through verbatim when no control
// rune was present ("\xffok" stayed invalid) while an ESC-bearing variant
// was mapped to valid text: same sink, encoding depended on input. Invalid
// bytes now become U+FFFD on every path.
func TestSnippetInvalidUTF8BecomesReplacement(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"\xffok\x80", "ok\xff"} {
		got := Snippet(in)
		if !utf8.ValidString(got) {
			t.Errorf("Snippet(%q) = %q invalid UTF-8", in, got)
		}
	}
	if got := Snippet("\xffok\x80"); got != "\ufffdok\ufffd" {
		t.Errorf("Snippet invalid = %q, want replacement runes", got)
	}
	// Valid text with no controls is untouched (fast path).
	if got := Snippet("héllo 😀"); got != "héllo 😀" {
		t.Errorf("Snippet(valid) = %q", got)
	}
}

// LastLine parses a provider's final JSON line: a UTF-8 BOM (Windows
// editor / CLI) glued to "{" failed json.Unmarshal downstream.
func TestLastLineStripsBOM(t *testing.T) {
	t.Parallel()
	if got := LastLine("\ufeff{\"bcId\":\"abc\"}\n"); got != `{"bcId":"abc"}` {
		t.Errorf("LastLine(BOM json) = %q", got)
	}
	if got := LastLine("noise\n\ufeff{\"bcId\":\"abc\"}\r\n"); got != `{"bcId":"abc"}` {
		t.Errorf("LastLine(BOM tail line) = %q", got)
	}
}

func TestTrimEnvTokenUnicodeSpaceAndBOM(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"\u00a0ssh\u00a0":     "ssh",
		"\u200bssh\u200b":     "ssh",
		"\ufeffssh":           "ssh",
		"\u2060grok\u2063":    "grok",
		"\u202fgrok\u2003":    "grok",
		"  ssh ":              "ssh",
		"ssh":                 "ssh",
		"\u00a0":              "",
		"\u00a0/my key\u00a0": "/my key",
	} {
		if got := TrimEnvToken(in); got != want {
			t.Errorf("TrimEnvToken(%q) = %q, want %q", in, got, want)
		}
	}
}
