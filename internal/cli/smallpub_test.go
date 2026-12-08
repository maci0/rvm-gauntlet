package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadSmallPubBoundsSiblingRead pins the bound on doctor's sibling
// .pub read: an oversized sibling reads as absent (error) instead of
// buffering whole.
func TestReadSmallPubBoundsSiblingRead(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "id.pub")
	if err := os.WriteFile(p, []byte(strings.Repeat("p", maxPubKeyBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSmallPub(p); err == nil {
		t.Fatal("oversized .pub: want error")
	}
	if err := os.WriteFile(p, []byte("ssh-ed25519 AAAA"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := readSmallPub(p)
	if err != nil || string(b) != "ssh-ed25519 AAAA" {
		t.Fatalf("small .pub: b=%q err=%v", b, err)
	}
}
