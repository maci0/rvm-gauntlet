package backend

import "testing"

// TestParseHostRejectsZone: an IPv6 zone (fe80::1%eth0) has no
// known_hosts/DNS identity here — session validation's
// canonicalSSHAddr round-trip (net.ParseIP + JoinHostPort) drops or
// mangles the zone — so parseHost must reject it like any other
// non-canonical host rather than persist an unloadable session.
func TestParseHostRejectsZone(t *testing.T) {
	for _, spec := range []string{"[fe80::1%eth0]:22", "[fe80::1%25eth0]:22", "fe80::1%eth0"} {
		if u, a, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) = %q, %q, want error", spec, u, a)
		}
	}
}
