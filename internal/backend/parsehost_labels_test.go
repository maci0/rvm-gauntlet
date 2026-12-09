package backend

import "testing"

// TestParseHostRejectsEmptyLabels pins the host_roundtrip_test.go contract
// (a spec parseHost accepts yields a session session.Save accepts): empty
// DNS labels ("a..b", ".box") fail session's canonicalSSHAddr, so parseHost
// refuses them at launch rather than persist a session that cannot load.
func TestParseHostRejectsEmptyLabels(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"a..b", ".box", "a...b", ".box:2222", "me@.box", "a..b:2222", "..box", "box.."} {
		// "box.." strips trailing root dots to valid "box"; handled below.
		if spec == "box.." {
			continue
		}
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted, want rejection (empty DNS label)", spec)
		}
	}
	if _, addr, err := parseHost("box.."); err != nil || addr != "box:22" {
		t.Errorf("parseHost(box..) = %q, %v; want box:22 (trailing root dots still fold)", addr, err)
	}
}
