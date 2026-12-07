package backend

import "testing"

// TestParseHostRejectsEmptyLabels pins the round-trip contract in
// host_roundtrip_test.go: a spec parseHost accepts must produce a session
// session.Save accepts. Empty DNS labels ("a..b", ".box") are rejected by
// session's canonicalSSHAddr, so parseHost must refuse them at launch
// instead of persisting a session that can never load back.
func TestParseHostRejectsEmptyLabels(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"a..b", ".box", "a...b", ".box:2222", "me@.box", "a..b:2222", "..box", "box.."} {
		// "box.." strips trailing root dots to "box" and is valid; handled below.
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
