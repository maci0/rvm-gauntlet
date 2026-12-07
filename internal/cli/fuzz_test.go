package cli

import (
	"math/big"
	"strings"
	"testing"
)

// validVersionShape is the oracle for parseVersion's contract: a.b.c with
// optional leading v, decimal digits only.
func validVersionShape(s string) bool {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// parseableVersion is validVersionShape plus "every component fits int":
// parseVersion rejects an overflowing component as unparseable rather than
// wrapping, so the oracle's parseable set is shape-valid AND fitting.
func parseableVersion(s string) bool {
	if !validVersionShape(s) {
		return false
	}
	for _, p := range strings.Split(strings.TrimPrefix(s, "v"), ".") {
		n, ok := new(big.Int).SetString(p, 10)
		if !ok || n.BitLen() > 63 {
			return false
		}
	}
	return true
}

// bigVersionCompare is the oracle compareVersion must match for parseable
// inputs: arbitrary-precision comparison, so an overflowing component
// cannot wrap around and flip the ordering.
func bigVersionCompare(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := range pa {
		x, _ := new(big.Int).SetString(pa[i], 10)
		y, _ := new(big.Int).SetString(pb[i], 10)
		if c := x.Cmp(y); c != 0 {
			return c
		}
	}
	return 0
}

// FuzzCompareVersion fuzzes the version parser behind update's
// newer/older decisions. Tags arrive from the GitHub API, so overflow and
// malformed shapes must degrade to "unparseable" (2), never to a wrapped
// numeric comparison.
func FuzzCompareVersion(f *testing.F) {
	for _, s := range [][2]string{
		{"v0.1.2", "0.1.1"},
		{"0.1.1", "0.1.1"},
		{"v1.0.0", "0.9.9"},
		{"v01.002.3", "1.2.3"},
		{"dev", "0.1.0"},
		{"", "1.2.3"},
		{"v1.2.3.4", "1.2.3"},
		{"9223372036854775808.0.0", "0.0.1"}, // MaxInt+1: wraps negative without a guard
		{"0.0.1", "18446744073709551615.0.0"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a) > 128 || len(b) > 128 {
			return
		}
		got := compareVersion(a, b)
		if !parseableVersion(a) || !parseableVersion(b) {
			if got != 2 {
				t.Fatalf("compareVersion(%q, %q) = %d, want 2 for unparseable input", a, b, got)
			}
			if isOlder(a, b) || isOlder(b, a) {
				t.Fatalf("isOlder(%q, %q): unparseable input must be neither older nor newer", a, b)
			}
			return
		}
		if want := bigVersionCompare(a, b); got != want {
			t.Fatalf("compareVersion(%q, %q) = %d, want %d", a, b, got, want)
		}
		if rc := compareVersion(b, a); rc != -got {
			t.Fatalf("compareVersion(%q, %q) = %d, reverse = %d", a, b, got, rc)
		}
	})
}
