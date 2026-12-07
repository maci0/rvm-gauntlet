package textbound

import (
	"strings"
	"testing"
)

// Error snippets reach the operator terminal: OSC hyperlinks/clipboard
// writes, CR overwrites and other C0/C1 controls must not survive.
func TestSnippetStripsControls(t *testing.T) {
	in := "ok\x1b]8;;https://evil\x07link\x1b]8;;\x07 \x1b[31mred\x1b[0m\rnext\x00line\tkeep\nnew"
	got := Snippet(in)
	if strings.ContainsAny(got, "\x1b\x07\r\x00") {
		t.Errorf("Snippet kept controls: %q", got)
	}
	if !strings.Contains(got, "\tkeep\nnew") || !strings.Contains(got, "red") {
		t.Errorf("Snippet mangled printable text: %q", got)
	}
	if got2 := TruncateBytes([]byte(in), 512); strings.ContainsAny(got2, "\x1b\x07\r\x00") {
		t.Errorf("TruncateBytes kept controls: %q", got2)
	}
}
