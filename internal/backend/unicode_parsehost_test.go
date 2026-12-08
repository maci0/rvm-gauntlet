package backend

import "testing"

func TestParseHostRejectsUnicodeSpaceUser(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"u\u00a0s@box", "u\u2003s@box", "u\u202fs@box", "u\u3000s@box", "\u00a0@box", "us\u00a0@box"} {
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted Unicode-space user", spec)
		}
	}
	// Controls/format chars IDNA would silently strip (U+200B) or the ASCII
	// lists miss (DEL, C1 NEL) must be rejected in user and host alike.
	for _, spec := range []string{"u\u007fser@box", "u\u0085ser@box", "bo\u200bcher.example", "bo\u202echer.example", "us\ufeffer@box"} {
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted control/format char", spec)
		}
	}
	// ASCII space user remains rejected, plain user still accepted.
	if _, _, err := parseHost("u s@box"); err == nil {
		t.Error("parseHost accepted ASCII-space user")
	}
	if u, a, err := parseHost("me@box"); err != nil || u != "me" || a != "box:22" {
		t.Errorf("parseHost(me@box) = %q %q %v", u, a, err)
	}
	// Invisible Mn/Lo/Zl runes IDNA silently drops (verified: each mapped
	// to box.example) must be rejected, not aliased onto one A-label.
	for _, spec := range []string{
		"bo\u034fx.example", "bo\ufe00x.example", "bo\u115fx.example",
		"bo\u1160x.example", "bo\u17b4x.example", "bo\u2028x.example",
		"us\u034fer@box", "us\ufe0fer@box",
	} {
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted IDNA-droppable invisible rune", spec)
		}
	}
	// Mongolian free variation selectors (Mn, U+180B-U+180D/U+180F)
	// are IDNA-droppable exactly like the Cf set: bo+U+180B+cher.example
	// maps to bocher.example, and a user carrying one passed
	// hasHostControl unchecked while the host spelling was refused
	// only by the A-label round-trip. Refuse them in user and host.
	for _, spec := range []string{
		"bo᠋cher.example", "bo᠏cher.example",
		"us᠋er@box", "us᠏er@box",
	} {
		if _, _, err := parseHost(spec); err == nil {
			t.Errorf("parseHost(%q) accepted Mongolian FVS invisible rune", spec)
		}
	}
	// An NFD-spelled user (macOS input) must persist NFC like the host
	// (known_hosts compares the NFC form byte-for-byte): SSH user names
	// are byte-compared, so the NFD and NFC spellings dialed different
	// logins, and only the host half was folded.
	if u, addr, err := parseHost("café@box"); err != nil || u != "café" || addr != "box:22" {
		t.Errorf("parseHost(NFD user) = %q %q %v, want NFC user", u, addr, err)
	}
	// A legitimate combining mark still passes (NFD é), and the
	// compatibility fold K→k is the only fold the round-trip allows:
	// ToUnicode(Kelvin) is "kelvin", EqualFold-equal to the input.
	if _, addr, err := parseHost("kelvin.example"); err != nil || addr != "kelvin.example:22" {
		t.Errorf("parseHost(kelvin.example) = %q, %v", addr, err)
	}
	if _, addr, err := parseHost("buch\u0065\u0301r.example"); err != nil {
		t.Errorf("parseHost(NFD) rejected legitimate combining mark: %v (%q)", err, addr)
	}
}
