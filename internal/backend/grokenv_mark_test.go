//go:build unix

package backend

import (
	"encoding/binary"
	"strings"
	"testing"
)

// The nonce marks a deploy write's text as new: Grok drops a write
// whose text matches an earlier version, and a wall-clock mark repeats
// after a backward clock step (or a replayed fixed App.Now). Every call
// must return fresh whitespace-only text.
func TestGrokEnvMarkAlwaysNew(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		m := grokEnvMark()
		if m == "" {
			t.Fatal("empty mark")
		}
		if strings.Trim(m, " \t") != "" {
			t.Fatalf("mark %q is not whitespace-only", m)
		}
		if seen[m] {
			t.Fatalf("mark %q repeated", m)
		}
		seen[m] = true
	}
}

// markLine's fields are fixed width, so no counter or random value renders
// another's line. Unpadded binary would: counter 1 with random halves 0 and 2
// ("1"+"0"+"10") and counter 2 with halves 1 and 0 ("10"+"1"+"0") both spell
// "1010", and a repeated nonce makes Grok drop the deploy write it marks.
func TestGrokEnvMarkFieldsDoNotShift(t *testing.T) {
	pair := func(hi, lo uint32) [8]byte {
		var b [8]byte
		binary.BigEndian.PutUint32(b[:4], hi)
		binary.BigEndian.PutUint32(b[4:], lo)
		return b
	}
	seen := map[string]bool{}
	for _, c := range []struct {
		n uint64
		b [8]byte
	}{{1, pair(0, 2)}, {2, pair(1, 0)}, {1, [8]byte{}}, {2, [8]byte{}}} {
		m := markLine(c.n, c.b)
		if strings.Trim(m, " \t") != "" {
			t.Fatalf("mark of counter %d is not whitespace-only: %q", c.n, m)
		}
		if len(m) != 128 {
			t.Fatalf("mark of counter %d is %d bits wide, want 128", c.n, len(m))
		}
		if seen[m] {
			t.Fatalf("mark of counter %d repeats an earlier one: %q", c.n, m)
		}
		seen[m] = true
	}
}
