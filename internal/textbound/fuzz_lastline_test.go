package textbound

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzLastLine fuzzes LastLine, the parser for a provider CLI's final
// JSON line. The output is untrusted (remote/provider text): ANSI/OSC
// escapes, a leading BOM, blank/format-only tails and invalid UTF-8 all
// arrive in practice. Invariants: never panics, never invents bytes
// (output is a subsequence of the input modulo the one stripped BOM),
// no ESC survives, and a line that parses as one complete JSON document
// offered as the last non-blank line comes back byte-exact.
func FuzzLastLine(f *testing.F) {
	for _, s := range []string{
		"{\"bcId\":\"x\"}\n",
		"\x1b[31m{\"bcId\":\"x\"}\x1b[0m\n",
		"noise\n{\"a\":1}\n\x1b[2K\n",
		"{\"a\":1}\r\n",
		"\ufeff{\"a\":1}",
		"{\"a\":1}\n\u200b\n\n",
		"{\n\"a\":1\n}\n",
		"\x1b]8;;http://evil\x07{\"a\":1}\n",
		"{\"a\":1}\n\x1b]unterminated",
		"",
		"\n\n\n",
		"only\n",
		"{\x1bé{\"a\":1}",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		if len(in) > 1<<20 {
			return
		}
		got := LastLine(in)
		if strings.ContainsRune(got, 0x1b) {
			t.Fatalf("LastLine(%q) = %q still contains ESC", in, got)
		}
		if !utf8.ValidString(got) && utf8.ValidString(in) {
			// stripANSI copies bytes verbatim except escape spans;
			// valid input without a split rune must stay valid.
			// (ESC before a multi-byte rune drops the rune, never
			// half of it.)
			t.Fatalf("LastLine(%q) = %q is invalid UTF-8 from valid input", in, got)
		}
		// Output bytes (minus one BOM) appear in order in the input:
		// LastLine only deletes escape spans and earlier lines.
		if !isByteSubsequence([]byte(strings.TrimPrefix(got, "\ufeff")), []byte(in)) {
			t.Fatalf("LastLine(%q) = %q invented bytes", in, got)
		}
		// A single-line strict JSON document (possibly ANSI-wrapped in
		// the fuzz input is out of scope here) survives byte-exact:
		// when the whole input is one non-blank line, LastLine is it
		// (CR/BOM trimmed).
		if !strings.Contains(in, "\n") && !strings.ContainsRune(in, 0x1b) && utf8.ValidString(in) {
			want := strings.TrimSuffix(strings.TrimPrefix(in, "\ufeff"), "\r")
			want = strings.TrimPrefix(want, "\ufeff")
			// isBlankRune also treats C0/C1 controls as blank, so a
			// control-only line does not win — mirror it exactly.
			if strings.TrimFunc(want, isBlankRune) != "" && got != want {
				t.Fatalf("LastLine single line %q = %q, want %q", in, got, want)
			}
			if json.Valid([]byte(want)) && got != want {
				t.Fatalf("LastLine(%q) = %q, want exact JSON %q", in, got, want)
			}
		}
	})
}

func isByteSubsequence(needle, hay []byte) bool {
	if len(needle) == 0 {
		return true
	}
	j := 0
	for i := 0; i < len(hay) && j < len(needle); i++ {
		if hay[i] == needle[j] {
			j++
		}
	}
	return j == len(needle)
}
