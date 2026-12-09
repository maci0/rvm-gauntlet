package backend

import (
	"strings"
	"testing"
)

// Privacy: --host carries the SSH login (user@host) and its parse errors
// reach shareable stderr, so none may carry the raw spec (the non-ASCII
// IDNA round-trip rejection is the branch at risk).
func TestParseHostErrorOmitsSpec(t *testing.T) {
	t.Parallel()
	if _, _, err := parseHost("alice-priv@ｂｏｘ.example"); err == nil {
		t.Fatal("want bad host name error")
	} else if strings.Contains(err.Error(), "alice-priv") || strings.Contains(err.Error(), "ｂｏｘ") {
		t.Errorf("parseHost error leaks login/host spec: %v", err)
	}
}

// Privacy: the key-type field (first whitespace token of the .pub line)
// of a malformed key can be user@host-shaped; the error must collapse
// controls/newlines, not echo it verbatim.
func TestValidPubKeyTypeErrorSanitizes(t *testing.T) {
	t.Parallel()
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if _, err := validPubkey("badtype\nforged-line " + blob); err == nil {
		t.Fatal("want unsupported type error")
	} else if strings.Contains(err.Error(), "\nforged-line") || strings.Contains(err.Error(), "\x1b[") {
		t.Errorf("validPubkey error carries raw token: %q", err.Error())
	}
}
