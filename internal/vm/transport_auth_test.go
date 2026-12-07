package vm

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// authFor must fail closed on an unknown transport: falling through to
// auth() would offer file+agent keys to a dial path that has no defined
// authentication contract.
func TestAuthForUnknownTransport(t *testing.T) {
	t.Setenv("RVM_SSH_KEY", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("SSH_AUTH_SOCK", "")
	if _, _, err := authFor("carrier-pigeon"); err == nil || !strings.Contains(err.Error(), "unknown transport") {
		t.Errorf("authFor(carrier-pigeon) err = %v, want unknown transport", err)
	}
	s := &session.Session{ID: "20261207-150405", Backend: "ssh", Transport: "carrier-pigeon", Addr: "127.0.0.1:1", User: "me"}
	if _, err := Dial(context.Background(), s); err == nil || !strings.Contains(err.Error(), "unknown transport") {
		t.Errorf("Dial unknown transport err = %v, want unknown transport", err)
	}
}
