package ntfy

import (
	"bytes"
	"strings"
	"testing"
)

// TestNewTopicFromSeededReader: the same entropy bytes always yield the same topic,
// which is what lets a simulation reproduce the topic URL in a cloud launch.
// Production NewTopic stays on crypto/rand (see TestNewTopic); this seam must never replace it.
func TestNewTopicFromSeededReader(t *testing.T) {
	t.Parallel()
	seed := bytes.Repeat([]byte{0xab}, 16)
	a, err := NewTopicFrom(bytes.NewReader(seed))
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewTopicFrom(bytes.NewReader(seed))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("seeded topics differ: %q vs %q", a, b)
	}
	if want := "sortie-" + strings.Repeat("ab", 16); a != want {
		t.Errorf("topic = %q, want %q", a, want)
	}
	other, err := NewTopicFrom(bytes.NewReader(bytes.Repeat([]byte{0xcd}, 16)))
	if err != nil {
		t.Fatal(err)
	}
	if other == a {
		t.Errorf("different seeds gave same topic %q", a)
	}
	// A short reader must error, never a zero-padded (guessable) topic.
	if topic, err := NewTopicFrom(bytes.NewReader([]byte{1, 2})); err == nil || topic != "" {
		t.Errorf("short reader: topic = %q, err = %v; want error and no topic", topic, err)
	}
	if topic, err := NewTopicFrom(bytes.NewReader(nil)); err == nil || topic != "" {
		t.Errorf("empty reader: topic = %q, err = %v; want error and no topic", topic, err)
	}
}
