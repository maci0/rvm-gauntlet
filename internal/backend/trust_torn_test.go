package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTrustRepairsTornAppend: a crash mid-append leaves a partial section
// for the folder at EOF. The next trust call must drop the torn tail and
// write one complete entry — not append another half-section on top of
// invalid TOML, which would fail identically forever. Other folders'
// entries survive verbatim, and a rerun after repair is a no-op.
func TestTrustRepairsTornAppend(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := "/some/repo"
	other := "[folders.\"/other\"]\ntrusted = true\ndecided_at = 1\n"
	for _, torn := range []string{
		"\n[folders.\"/some/repo\"]\ntrusted = tr",                  // torn mid-value
		"\n[folders.\"/some/repo\"]\n",                              // header only
		"\n[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = ", // torn last line
	} {
		path := writeHomeFile(t, ".grok/trusted_folders.toml", other+torn)
		if err := trustGrokFolder(dir); err != nil {
			t.Fatalf("torn %q: trust: %v", torn, err)
		}
		b, _ := os.ReadFile(path)
		text := string(b)
		if strings.Count(text, "[folders."+`"/some/repo"`+"]") != 1 {
			t.Errorf("torn %q: repaired file has %d sections for dir:\n%q", torn, strings.Count(text, dir), text)
		}
		if !strings.Contains(text, other) {
			t.Errorf("torn %q: other folder entry lost:\n%q", torn, text)
		}
		if !strings.Contains(text, "trusted = true\ndecided_at = ") {
			t.Errorf("torn %q: repaired entry incomplete:\n%q", torn, text)
		}
		// Rerun converges: no second section, file unchanged.
		if err := trustGrokFolder(dir); err != nil {
			t.Fatalf("torn %q: rerun: %v", torn, err)
		}
		b2, _ := os.ReadFile(path)
		if string(b2) != text {
			t.Errorf("torn %q: rerun changed file:\nbefore %q\nafter  %q", torn, text, b2)
		}
		_ = filepath.Separator
	}
	// A complete entry is never dropped or rewritten.
	path := writeHomeFile(t, ".grok/trusted_folders.toml",
		other+"\n[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = 42\n")
	before, _ := os.ReadFile(path)
	if err := trustGrokFolder(dir); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Errorf("complete entry rewritten:\nbefore %q\nafter  %q", before, after)
	}
}
