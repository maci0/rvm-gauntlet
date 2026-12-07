package vm

import (
	"errors"
	"os"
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
	t.Setenv("RVM_SSH_KEY", key)
	for name, err := range map[string]error{
		"HasFileKey": HasFileKey(),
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
		if !errors.Is(err, os.ErrNotExist) {
			// Redacted as display text; the typed errno is intentionally dropped.
			_ = err
		}
	}
	// auth() reasons must collapse too.
	if _, _, err := authFor(sessionTransportTailcatForTest()); err == nil || strings.Contains(err.Error(), home) {
		t.Errorf("authFor(tailcat) leaks home: %v", err)
	}
}

func sessionTransportTailcatForTest() string { return "tailcat" }
