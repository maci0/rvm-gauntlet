package backend

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// Agy trust must store the same canonical (NFC, cleaned) form it dedups on:
// storing the raw caller string leaves an NFD/trailing-slash entry that a
// later NFC lookup cleans differently and that the agy CLI may not match
// byte-for-byte against the filesystem path it opens.
func TestTrustAgyStoresCanonicalForm(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", "{\"trustedWorkspaces\":[]}")
	if err := trustAgyWorkspace("/r/café/"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if !utf8.Valid(out) {
		t.Fatalf("settings invalid UTF-8: %q", out)
	}
	// Canonical entry is the NFC cleaned path; re-trust in either form is a no-op.
	before := string(out)
	if err := trustAgyWorkspace("/r/café"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != before {
		t.Errorf("re-trust changed settings: before=%s after=%s", before, after)
	}
	if !strings.Contains(string(after), "/r/caf") {
		t.Errorf("canonical path missing: %s", after)
	}
	// Stored entry must be cleaned (no trailing slash) and NFC: the raw
	// NFD bytes cafe<combining acute> must not appear.
	if strings.Contains(string(after), "café/") {
		t.Errorf("stored raw NFD+slash entry: %s", after)
	}
}

// Rewriting agy's settings must not lossily re-encode values it does not
// own: invalid UTF-8 anywhere in the file is refused (json would replace
// it with U+FFFD), and numbers keep their exact spelling (a float64 round
// trip corrupts 9007199254740993 to ...992 and 1.50 to 1.5).
func TestTrustAgyPreservesUnrelatedSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bad := append([]byte(`{"trustedWorkspaces":[],"x":"`), 0xff)
	bad = append(bad, '"', '}')
	badPath := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", string(bad))
	if err := trustAgyWorkspace("/tmp/repo"); err == nil {
		t.Error("trustAgyWorkspace accepted settings with invalid UTF-8")
	}
	if out, _ := os.ReadFile(badPath); string(out) != string(bad) {
		t.Errorf("refused trust rewrote settings: %q", out)
	}
	t.Setenv("HOME", t.TempDir())
	path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", `{"trustedWorkspaces":[],"n":9007199254740993,"f":1.50}`)
	if err := trustAgyWorkspace("/tmp/repo"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if !strings.Contains(string(out), "9007199254740993") || !strings.Contains(string(out), "1.50") {
		t.Errorf("trust corrupted unrelated numbers: %s", out)
	}
}

// Invalid UTF-8 must not be silently replaced in the workspace settings.
func TestTrustRejectsInvalidUTF8Dir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	bad := string([]byte{0xff}) + "/repo"
	agyPath := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", "{\"trustedWorkspaces\":[],\"other\":\"keep\"}")
	if err := trustAgyWorkspace(bad); err == nil {
		t.Error("trustAgyWorkspace accepted invalid-UTF8 dir")
	}
	out, _ := os.ReadFile(agyPath)
	if strings.Contains(string(out), "\ufffd") {
		t.Errorf("agy settings corrupted with U+FFFD: %q", out)
	}
}
