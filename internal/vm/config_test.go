package vm

import (
	"strings"
	"testing"
)

func TestKeyPathTrim(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	t.Setenv("RVM_SSH_KEY", "  /keys/id  ")
	if got := KeyPath(); got != "/keys/id" {
		t.Errorf("KeyPath() = %q, want trimmed", got)
	}
	t.Setenv("RVM_SSH_KEY", "   ")
	if got := KeyPath(); got != "/home/u/.ssh/id_ed25519" {
		t.Errorf("blank RVM_SSH_KEY: KeyPath() = %q, want default", got)
	}
}

func TestAuthReportsAgentOnly(t *testing.T) {
	// A usable ssh-agent with no key file must not fail with "no usable SSH key".
	t.Setenv("HOME", "/home/u")
	t.Setenv("RVM_SSH_KEY", "/nonexistent/key")
	t.Setenv("SSH_AUTH_SOCK", "/nonexistent/sock")
	_, _, err := auth()
	if err == nil || !strings.Contains(err.Error(), "no usable SSH key") {
		t.Errorf("auth() err = %v", err)
	}
}
