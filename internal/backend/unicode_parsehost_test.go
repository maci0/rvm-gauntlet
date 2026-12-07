package backend

import "testing"

func TestParseHostRejectsUnicodeSpaceUser(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"u\u00a0s@box", "u\u2003s@box", "u\u202fs@box", "u\u3000s@box", "\u00a0@box", "us\u00a0@box"} {
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted Unicode-space user", spec)
		}
	}
	// ASCII space user remains rejected, plain user still accepted.
	if _, _, err := parseHost("u s@box"); err == nil {
		t.Error("parseHost accepted ASCII-space user")
	}
	if u, a, err := parseHost("me@box"); err != nil || u != "me" || a != "box:22" {
		t.Errorf("parseHost(me@box) = %q %q %v", u, a, err)
	}
}
