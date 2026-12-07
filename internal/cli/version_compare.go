package cli

import "strings"

// parseVersion parses a.b.c with an optional leading v. ok is false for
// anything else (a dev build, a prerelease tag).
func parseVersion(s string) ([3]int, bool) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, p := range parts {
		n := 0
		if p == "" {
			return [3]int{}, false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return [3]int{}, false
			}
			n = n*10 + int(r-'0')
		}
		out[i] = n
	}
	return out, true
}

// compareVersion returns -1, 0 or 1 comparing a to b, or 2 if either side
// does not parse.
func compareVersion(a, b string) int {
	ta, oka := parseVersion(a)
	tb, okb := parseVersion(b)
	if !oka || !okb {
		return 2
	}
	for i := range ta {
		if ta[i] != tb[i] {
			if ta[i] < tb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// isNewer reports whether tag is strictly newer than version. An
// unparseable side (dev build, odd tag) is never newer, nor older: update
// then falls back to its plain inequality check.
func isNewer(tag, version string) bool {
	return compareVersion(tag, version) == 1
}

// isOlder reports whether tag is strictly older than version, so a build
// ahead of the latest release is never silently downgraded.
func isOlder(tag, version string) bool {
	return compareVersion(tag, version) == -1
}
