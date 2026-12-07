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
			// A component that overflows int would wrap and flip the comparison (a huge
			// tag reading as older than the running build); treat it as unparseable,
			// like any other non-version. Tags are a.b.c with small components in practice.
			d := int(r - '0')
			if n > (1<<63-1-d)/10 {
				return [3]int{}, false
			}
			n = n*10 + d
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
// unparseable side (dev build, odd tag) is never newer, nor older.
func isNewer(tag, version string) bool {
	return compareVersion(tag, version) == 1
}

// isOlder reports whether tag is strictly older than version, so a build
// ahead of the latest release is never silently downgraded. An
// unparseable side (dev build, odd tag) is never older: update then
// falls back to its plain inequality check.
func isOlder(tag, version string) bool {
	return compareVersion(tag, version) == -1
}

// isNewer reports whether tag is strictly newer than version. Unparseable
// input is never newer (compareVersion returns 2), like isOlder above.
func isNewer(tag, version string) bool {
	return compareVersion(tag, version) == 1
}
