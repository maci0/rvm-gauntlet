package vm

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestKeyErrorsCollapseHome pins that key-path failures (doctor output is
// shareable bug-report text) never carry the raw $HOME path, including via
// the %w-wrapped os error.
func TestKeyErrorsCollapseHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")
	key := filepath.Join(home, ".ssh", "id_ed25519")
	t.Setenv("SORTIE_SSH_KEY", key)
	_, keyErr := FileKeyPubAndErr()
	for name, err := range map[string]error{
		"FileKeyPubAndErr": keyErr,
	} {
		if err == nil {
			t.Fatalf("%s(missing key) = nil, want error", name)
		}
		if strings.Contains(err.Error(), home) || strings.Contains(err.Error(), key) {
			t.Errorf("%s leaks raw key path %q: %v", name, key, err)
		}
		if !strings.Contains(err.Error(), "~/.ssh/id_ed25519") {
			t.Errorf("%s lost collapsed path: %v", name, err)
		}
		// RedactFSErr collapses ErrNotExist to the text "no such file" and
		// drops the typed errno grain — pin that exact rendering, so a
		// regression that stopped redacting (raw ".../no such file" path
		// text) or redacted it away entirely (bare "key unusable") fails
		// here instead of passing silently behind the no-leak checks.
		if !strings.HasSuffix(err.Error(), "no such file") {
			t.Errorf("%s(missing key) = %v, want redacted suffix %q", name, err, "no such file")
		}
	}
	// auth() reasons must collapse too.
	if _, _, err := authFor("tailcat"); err == nil || strings.Contains(err.Error(), home) {
		t.Errorf("authFor(tailcat) leaks home: %v", err)
	}
}
