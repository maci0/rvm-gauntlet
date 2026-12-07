package textbound

import (
	"strings"
	"testing"
)

func TestReadSnippetDrainsBody(t *testing.T) {
	t.Parallel()
	body := strings.NewReader(strings.Repeat("x", 100000))
	got := ReadSnippet(body, 512)
	if len(got) != 512 {
		t.Errorf("snippet = %d bytes, want 512", len(got))
	}
	if body.Len() != 0 {
		t.Errorf("undrained remainder = %d bytes, want 0 (connection reusable)", body.Len())
	}
}
