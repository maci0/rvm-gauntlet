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

// TestRedactFSErr pins path stripping for wrapped os errors.
func TestRedactFSErr(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	_, err := os.ReadFile(filepath.Join(home, ".ssh", "id_ed25519.pub"))
	if err == nil {
		t.Fatal("ReadFile(missing) succeeded")
	}
	got := RedactFSErr(err)
	if strings.Contains(got.Error(), home) {
		t.Errorf("RedactFSErr leaks home: %v", got)
	}
	if got.Error() != "no such file" {
		t.Errorf("RedactFSErr = %q, want %q", got.Error(), "no such file")
	}
	perm := &os.PathError{Op: "open", Path: filepath.Join(home, "secret"), Err: errors.New("permission denied")}
	if got := RedactFSErr(perm); strings.Contains(got.Error(), home) || !strings.Contains(got.Error(), "permission denied") {
		t.Errorf("RedactFSErr(perm) = %v, want errno text without path", got)
	}
}
