//go:build unix

package backend

import (
	"encoding/binary"
	"fmt"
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

// Byte-array rendering is the fast path over %b plus a per-call replacer, so
// the old composition stays the reference a rerun compares against: a
// differing bit spells another mark, or drops the digit-delimiting space.
func TestGrokEnvMarkMatchesStringReference(t *testing.T) {
	reference := func(n uint64, b [8]byte) string {
		bits := fmt.Sprintf("%064b%032b%032b", n, binary.BigEndian.Uint32(b[:4]), binary.BigEndian.Uint32(b[4:]))
		return strings.NewReplacer("0", " ", "1", "\t").Replace(bits)
	}
	pair := func(hi, lo uint32) [8]byte {
		var b [8]byte
		binary.BigEndian.PutUint32(b[:4], hi)
		binary.BigEndian.PutUint32(b[4:], lo)
		return b
	}
	for _, c := range []struct {
		n uint64
		b [8]byte
	}{
		{0, [8]byte{}},
		{1, pair(0, 2)},
		{2, pair(1, 0)},
		{^uint64(0), [8]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}},
		{1 << 63, pair(0x80000000, 1)},
		{0xdeadbeef, pair(0xdeadbeef, 0xfeedface)},
		{42, [8]byte{0, 1, 2, 3, 4, 5, 6, 7}},
	} {
		if got, want := markLine(c.n, c.b), reference(c.n, c.b); got != want {
			t.Errorf("markLine(%d, %x) = %q, reference %q", c.n, c.b, got, want)
		}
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
