package ntfy

import (
	"bytes"
	"strings"
	"testing"
)

// TestNewTopicFromSeededReader: the same entropy bytes always yield the same topic,
// which is what lets a simulation replay a cloud launch from one seed. Production
// NewTopic stays on crypto/rand (see TestNewTopic); this seam must never replace it.
func TestNewTopicFromSeededReader(t *testing.T) {
	t.Parallel()
	seed := bytes.Repeat([]byte{0xab}, 16)
	a := NewTopicFrom(bytes.NewReader(seed))
	b := NewTopicFrom(bytes.NewReader(seed))
	if a != b {
		t.Errorf("seeded topics differ: %q vs %q", a, b)
	}
	if want := "rvm-" + strings.Repeat("ab", 16); a != want {
		t.Errorf("topic = %q, want %q", a, want)
	}
	other := NewTopicFrom(bytes.NewReader(bytes.Repeat([]byte{0xcd}, 16)))
	if other == a {
		t.Errorf("different seeds gave same topic %q", a)
	}
}
