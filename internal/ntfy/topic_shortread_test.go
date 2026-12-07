package ntfy

import (
	"io"
	"strings"
	"testing"
)

// TestNewTopicFromShortReader: a short/erroring entropy reader must not
// silently degrade to a predictable all-zero (or partially zero) topic.
// The topic is the only secret guarding the tailcat address report
// (THREAT_MODEL T2): an empty reader yielding rvm-000...0 is guessable by
// anyone, letting them post a fake address ahead of the VM.
func TestNewTopicFromShortReader(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		r    io.Reader
	}{
		{"empty", strings.NewReader("")},
		{"short-4", io.LimitReader(strings.NewReader("abcd"), 4)},
		{"failing", &failAfter{N: 4}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("NewTopicFrom(%s) did not panic on short/failing reader", tc.name)
				}
			}()
			got := NewTopicFrom(tc.r)
			t.Errorf("NewTopicFrom(%s) = %q, want panic on insufficient entropy", tc.name, got)
		}()
	}
	// Full-entropy reader still works.
	if got := NewTopicFrom(strings.NewReader(strings.Repeat("x", 32))); len(got) != len("rvm-")+32 {
		t.Errorf("full-read topic = %q len %d", got, len(got))
	}
}

type failAfter struct{ N int }

func (f *failAfter) Read(p []byte) (int, error) {
	if f.N <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	k := f.N
	if k > len(p) {
		k = len(p)
	}
	for i := 0; i < k; i++ {
		p[i] = 0xab
	}
	f.N -= k
	return k, nil
}
