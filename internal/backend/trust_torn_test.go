package backend

import (
	"os"
	"strings"
	"testing"
)

// hasCompleteDirSection reports whether text holds a section for dir
// followed by a complete trusted/decided_at pair. Plain Contains of the
// header plus "decided_at = " would match the torn prefix itself
// ("decided_at = " at EOF with no digits), so require a digit.
func hasCompleteDirSection(text, dir string) bool {
	i := strings.Index(text, "[folders.\""+dir+"\"]")
	if i < 0 {
		return false
	}
	rest := text[i:]
	for _, line := range strings.Split(rest, "\n")[1:] {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") {
			break
		}
		if strings.HasPrefix(s, "decided_at = ") && len(s) > len("decided_at = ") {
			c := s[len("decided_at = ")]
			return c >= '0' && c <= '9'
		}
	}
	return false
}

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
		// The folder's own section must be the complete one: the other
		// entry's trusted/decided_at lines must not mask a torn section
		// for dir left unrepaired (a header-only torn section contains
		// the header, so a header-presence check alone passes vacuously).
		if !hasCompleteDirSection(text, dir) {
			t.Errorf("torn %q: dir section not completed:\n%q", torn, text)
		}
		// Rerun converges: no second section, file unchanged.
		if err := trustGrokFolder(dir); err != nil {
			t.Fatalf("torn %q: rerun: %v", torn, err)
		}
		b2, _ := os.ReadFile(path)
		if string(b2) != text {
			t.Errorf("torn %q: rerun changed file:\nbefore %q\nafter  %q", torn, text, b2)
		}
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
