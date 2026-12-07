package vm

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestFilePubKey(t *testing.T) {
	// Missing file: cloud dial would fail with this same error, so doctor/prepare say it now.
	t.Setenv("RVM_SSH_KEY", filepath.Join(t.TempDir(), "no-such-key"))
	if _, err := FilePubKey(); err == nil || !strings.Contains(err.Error(), "cloud VM") {
		t.Errorf("FilePubKey(missing) = %v, want cloud-VM guidance", err)
	}
	// Passphrase-protected key: ParsePrivateKey refuses it, and an agent holding it
	// does not help a cloud VM (authFor offers the file only) — still a failure here.
	_, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := ssh.MarshalPrivateKeyWithPassphrase(sk, "", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(t.TempDir(), "id_protected")
	if err := os.WriteFile(protected, pem.EncodeToMemory(enc), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RVM_SSH_KEY", protected)
	if _, err := FilePubKey(); err == nil {
		t.Error("FilePubKey(passphrase-protected) succeeded, want error")
	}
	// Unencrypted key file: passes (the agent-only test covers HasUsableKey via agent).
	plain, err := ssh.MarshalPrivateKey(sk, "")
	if err != nil {
		t.Fatal(err)
	}
	unprotected := filepath.Join(t.TempDir(), "id_plain")
	if err := os.WriteFile(unprotected, pem.EncodeToMemory(plain), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RVM_SSH_KEY", unprotected)
	if _, err := FilePubKey(); err != nil {
		t.Errorf("FilePubKey(unencrypted) = %v, want nil", err)
	}
	// FilePubKey derives the authorized line from the private key alone:
	// no sibling .pub is read, so a stale/mismatched .pub can never make
	// the VM authorize a different key than the client offers.
	pub, err := FilePubKey()
	if err != nil {
		t.Fatalf("FilePubKey = %v", err)
	}
	sp, err := ssh.NewPublicKey(sk.Public())
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))); pub != want {
		t.Errorf("FilePubKey = %q, want %q", pub, want)
	}
	// Missing key: same cloud guidance, collapsed path, no raw home leak shape.
	t.Setenv("RVM_SSH_KEY", filepath.Join(t.TempDir(), "no-such-key"))
	if _, err := FilePubKey(); err == nil || !strings.Contains(err.Error(), "cloud VM") {
		t.Errorf("FilePubKey(missing) = %v, want cloud-VM guidance", err)
	}
}
