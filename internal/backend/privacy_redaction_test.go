package backend

import (
	"strings"
	"testing"
)

// Privacy: --rvm-host carries the SSH login (user@host). Its parse errors
// reach shareable stderr, so the raw spec must never ride in them — the
// only branch naming it was the non-ASCII IDNA round-trip rejection.
func TestParseHostErrorOmitsSpec(t *testing.T) {
	t.Parallel()
	if _, _, err := parseHost("alice-priv@ｂｏｘ.example"); err == nil {
		t.Fatal("want bad host name error")
	} else if strings.Contains(err.Error(), "alice-priv") || strings.Contains(err.Error(), "ｂｏｘ") {
		t.Errorf("parseHost error leaks login/host spec: %v", err)
	}
}

// Privacy: the key-type field is the first whitespace token of the .pub
// line; a malformed key can put a user@host-shaped token there. The error
// must collapse controls/newlines instead of echoing it verbatim.
func TestValidPubKeyTypeErrorSanitizes(t *testing.T) {
	t.Parallel()
	blob := "AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if _, err := validPubkey("badtype\nforged-line " + blob); err == nil {
		t.Fatal("want unsupported type error")
	} else if strings.Contains(err.Error(), "\nforged-line") || strings.Contains(err.Error(), "\x1b[") {
		t.Errorf("validPubkey error carries raw token: %q", err.Error())
	}
}
