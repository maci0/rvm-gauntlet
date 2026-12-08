//go:build unix

package backend

import (
	"strings"
	"testing"
)

// The nonce marks a deploy write's text as new; a wall-clock-derived
// mark repeats after a backward clock step (or a replayed fixed
// App.Now), and Grok drops a write whose text matches an earlier
// version. Every call must return fresh whitespace-only text.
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
