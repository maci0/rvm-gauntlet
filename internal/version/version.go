// Package version parses and orders release versions (a.b.c, optional
// leading v) for cli's self-update check and github's release-cache pruning,
// so a wrapped or rejected tag means the same in both.
package version

import (
	"cmp"
	"strconv"
	"strings"
)

// Parse parses tag as dot-separated decimal components with an optional
// leading v; ok is false otherwise (empty component, suffix, int64
// overflow). It serves cli's three-component versions and github's
// variable-length cache tags.
func Parse(tag string) ([]int64, bool) {
	s := strings.TrimPrefix(tag, "v")
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	out := make([]int64, len(parts))
	for i, p := range parts {
		if p == "" {
			return nil, false
		}
		// Digits only: ParseInt alone would accept a leading '+'.
		for _, r := range p {
			if r < '0' || r > '9' {
				return nil, false
			}
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n < 0 {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}

// Compare orders pre-parsed tags, nil being the unparseable tag Parse returns:
// nil sorts below a parsed one, and missing components count as zero (1.2
// equals 1.2.0). Parsed input lets a sort parse each tag once.
func Compare(pa, pb []int64) int {
	switch {
	case pa == nil && pb == nil:
		return 0
	case pa == nil:
		return -1
	case pb == nil:
		return 1
	}
	for i := range max(len(pa), len(pb)) {
		var x, y int64
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	return 0
}

// CompareTags parses and compares two tags, returning -1, 0 or 1, or 2 if
// either side does not parse.
func CompareTags(a, b string) int {
	pa, _ := Parse(a)
	pb, _ := Parse(b)
	if pa == nil || pb == nil {
		return 2
	}
	return Compare(pa, pb)
}
