package textbound

import "testing"

// HasControl is the one home for the control/invisible-format rule session
// validation, gitrepo.ValidBranch and vm's TERM check share. Pin the union:
// C0/C1, bidi/format runes, line/paragraph separators and annotation
// controls refuse; variation selectors and ordinary Unicode letters pass
// (legit emoji branches carry U+FE0F), as do spaces — whitespace refusal
// stays with the TERM check's unicode.IsSpace half.
func TestHasControl(t *testing.T) {
	for _, s := range []string{"main", "café-😀-✈️", "xterm-256color", "vt\u00a0100", "a b"} {
		if HasControl(s) {
			t.Errorf("HasControl(%q) = true, want false", s)
		}
	}
	for _, s := range []string{"a\x00b", "a\x7fb", "a\u0085b", "main\u061Cevil", "main\u034fevil", "main\u2028evil", "main\uFFF9evil", "xterm\u200bfoo"} {
		if !HasControl(s) {
			t.Errorf("HasControl(%q) = false, want true", s)
		}
	}
}
