package backend

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tomlQuote must emit escapes a TOML parser accepts: Go's %q emits \xHH
// and \v, which TOML rejects wholesale (trusted_folders.toml then fails
// to parse for grok). Controls become \uXXXX; the \b \t \n \f \r escapes
// TOML shares with Go are kept. The written form must also dedup: a
// second trust of the same dir is a no-op, including through
// trustedFolderPresent's unquote of the written bytes.
func TestTrustGrokFolderControlChars(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".grok"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"/r/a\x01b", "/r/a\x0bb", "/r/a\x7fb", "/r/a\bb", "/r/a\tb"} {
		if err := trustGrokFolder(dir); err != nil {
			t.Fatalf("trust %q: %v", dir, err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
	text := string(b)
	for _, bad := range []string{`\x01`, `\x7f`, `\v`} {
		if strings.Contains(text, bad) {
			t.Errorf("trusted folders carry Go-only escape %s: %q", bad, text)
		}
	}
	for _, dir := range []string{"/r/a\x01b", "/r/a\x0bb"} {
		if !strings.Contains(text, tomlQuote(dir)) {
			t.Errorf("trusted folders lack TOML form of %q: %q", dir, text)
		}
		if u, err := strconv.Unquote(tomlQuote(dir)); err != nil || u != dir {
			// tomlQuote output is valid Go syntax only where escapes
			// coincide; the U+0001 form round-trips via tomlUnquote.
			if got, uerr := tomlUnquote(tomlQuote(dir)); uerr != nil || got != dir {
				t.Errorf("tomlQuote(%q) does not round-trip: %q, %v", dir, got, uerr)
			}
		}
		// Rerun: must not append a duplicate section.
		before := text
		if err := trustGrokFolder(dir); err != nil {
			t.Fatal(err)
		}
		after, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
		if string(after) != before {
			t.Errorf("re-trust of %q appended again", dir)
		}
	}
}

// A grok file already written by another tool with a TOML \u escape (or
// an NFD key) must still dedup: trustedFolderPresent decodes the escape
// instead of comparing raw bytes.
func TestTrustedFolderPresentTOMLEscapeAndNFD(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string
		dir  string
	}{
		{"toml-u01", "[folders.\"/r/a\\u0001b\"]\ntrusted = true\n", "/r/a\x01b"},
		{"toml-tab", "[folders.\"/r/a\\tb\"]\ntrusted = true\n", "/r/a\tb"},
		{"nfd", "[folders.\"/r/cafe\u0301\"]\ntrusted = true\n", "/r/caf\u00e9"},
	} {
		if !trustedFolderPresent([]byte(tc.file), tc.dir) {
			t.Errorf("%s: trustedFolderPresent missed %q in %q", tc.name, tc.dir, tc.file)
		}
	}
	if trustedFolderPresent([]byte("[folders.\"/r/other\"]\n"), "/r/cafe") {
		t.Error("trustedFolderPresent matched a different folder")
	}
}

// agy settings values this tool does not own must survive the
// read-modify-write byte-exact: a plain float64 decode rewrites integers
// past 2^53 (9007199254740993 -> 9007199254740992).
func TestTrustAgyPreservesUnrelatedNumbers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json",
		`{"trustedWorkspaces":[],"n":9007199254740993,"f":1.50,"keep":"x"}`)
	if err := trustAgyWorkspace("/new"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if !strings.Contains(string(out), "9007199254740993") {
		t.Errorf("agy settings corrupted unrelated large int: %s", out)
	}
	if !strings.Contains(string(out), `"keep": "x"`) && !strings.Contains(string(out), `"keep":"x"`) {
		t.Errorf("agy settings lost unrelated field: %s", out)
	}
}
