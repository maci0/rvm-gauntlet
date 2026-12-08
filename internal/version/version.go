// Package version parses and orders release versions (a.b.c with an
// optional leading v) for the only two consumers that need it: cli's
// self-update check and github's release-cache pruning. One parser, so a
// wrapped or rejected tag means the same thing in both layers.
package version

import (
	"strconv"
	"strings"
)

// Parse parses tag as dot-separated decimal components with an optional
// leading v. ok is false for anything else (empty component, suffix,
// overflow past int64). Components are int64 so Parse serves both cli's
// fixed three-component versions and github's variable-length cache tags.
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

// Compare orders pre-parsed tags: parseable before unparseable, missing
// components count as zero, so a shorter tag sorts below its extension.
// Taking parsed tags lets a sort parse each tag once.
func Compare(pa []int64, oka bool, pb []int64, okb bool) int {
	if oka && okb {
		for i := range max(len(pa), len(pb)) {
			var x, y int64
			if i < len(pa) {
				x = pa[i]
			}
			if i < len(pb) {
				y = pb[i]
			}
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
		}
		return 0
	}
	if oka != okb {
		if oka {
			return 1
		}
		return -1
	}
	return 0
}

// CompareTags parses and compares two tags, returning -1, 0 or 1, or 2 if
// either side does not parse.
func CompareTags(a, b string) int {
	pa, oka := Parse(a)
	pb, okb := Parse(b)
	if !oka || !okb {
		return 2
	}
	return Compare(pa, oka, pb, okb)
}
