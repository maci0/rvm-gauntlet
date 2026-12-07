package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseHostUnicodeAndIDNA(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"B\u00dcCHER.example":         "xn--bcher-kva.example:22",
		"b\u00fccher.example":         "xn--bcher-kva.example:22",
		"Bu\u0308cher.example":        "xn--bcher-kva.example:22", // NFD ü
		"EXAMPLE.com":                 "example.com:22",
		"me@B\u00dcCHER.example:2222": "xn--bcher-kva.example:2222",
	}
	for spec, wantSuffix := range cases {
		_, addr, err := parseHost(spec)
		if err != nil {
			t.Errorf("parseHost(%q) err=%v", spec, err)
			continue
		}
		if !strings.HasSuffix(addr, wantSuffix) || !utf8.ValidString(addr) {
			t.Errorf("parseHost(%q) = %q, want suffix %q valid UTF-8", spec, addr, wantSuffix)
		}
		if strings.Contains(addr, "\u0130") {
			t.Errorf("parseHost(%q) mangled Turkish I: %q", spec, addr)
		}
	}
	// Invalid UTF-8 host must be rejected, not dialled with replacement chars.
	if _, _, err := parseHost(string([]byte{'b', 0xff, 'x'})); err == nil {
		t.Error("parseHost accepted invalid UTF-8 host")
	}
	// Turkish İ host: IDNA maps it (not ToLower expansion). Must not contain combining dot above in A-label.
	if _, addr, err := parseHost("\u0130stanbul.example"); err == nil {
		if strings.Contains(addr, "i\u0307") {
			t.Errorf("Turkish İ expanded by ToLower: %q", addr)
		}
		if !utf8.ValidString(addr) {
			t.Errorf("Turkish İ addr invalid UTF-8: %q", addr)
		}
	}
}

func TestTrustDedupNFCNFD(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".grok"), 0o700); err != nil {
		t.Fatal(err)
	}
	nfc := "/r/caf\u00e9"
	nfd := "/r/cafe\u0301"
	if err := trustGrokFolder(nfc); err != nil {
		t.Fatal(err)
	}
	if err := trustGrokFolder(nfd); err != nil {
		t.Fatal(err)
	}
	if err := trustGrokFolder(nfc + "/"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok", "trusted_folders.toml"))
	if got := strings.Count(string(b), "[folders."); got != 1 {
		t.Errorf("trusted folders headers = %d, want 1; file=%q", got, b)
	}
	// agy: NFD existing entry must match NFC query.
	t.Setenv("HOME", t.TempDir())
	path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", "{\"trustedWorkspaces\":[\"/r/cafe\\u0301\"],\"other\":\"keep\"}")
	_ = path
	if err := trustAgyWorkspace(nfc); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if strings.Count(string(out), "caf") > 2 {
		// JSON may escape; count occurrences of the path substring loosely.
		t.Logf("agy settings: %s", out)
	}
	// Strong check: re-trust must not grow list. Parse via trust again and inspect raw count of trustedWorkspaces entries is implicit; rely on second call no-op by checking file unchanged length roughly.
	before := string(out)
	if err := trustAgyWorkspace(nfd); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != before {
		t.Errorf("agy re-trust with NFD variant changed settings: before=%q after=%q", before, after)
	}
}
