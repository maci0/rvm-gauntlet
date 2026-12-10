package session

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testSSHPubKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
}

func TestProviderSessionValidation(t *testing.T) {
	t.Parallel()
	st := Store{Dir: t.TempDir()}
	hk := testSSHPubKey(t)

	good := &Session{
		ID:        NewID(time.Now()),
		Backend:   "provider",
		Provider:  "my-cloud-1",
		Agent:     "vm.pool-abc12",
		Transport: TransportSSH,
		Addr:      "10.0.0.5:2222",
		User:      "runner",
		HostKey:   hk,
		Repo:      "o/repo",
		Workdir:   "~/.sortie/" + NewID(time.Now()) + "/repo",
	}
	good.Workdir = "~/.sortie/" + good.ID + "/repo"
	if err := st.Save(good); err != nil {
		t.Fatalf("Save valid provider session: %v", err)
	}
	loaded, err := st.Load(good.ID)
	if err != nil {
		t.Fatalf("Load valid provider session: %v", err)
	}
	if loaded.Provider != good.Provider || loaded.HostKey != good.HostKey || loaded.Agent != good.Agent {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", loaded, good)
	}

	bad := []struct {
		name string
		s    Session
	}{
		{"provider on ssh", Session{ID: "20261210-120000", Backend: "ssh", Provider: "foo"}},
		{"provider path traversal", Session{ID: "20261210-120001", Backend: "provider", Provider: "../evil"}},
		{"provider uppercase", Session{ID: "20261210-120002", Backend: "provider", Provider: "Bad"}},
		{"provider leading hyphen", Session{ID: "20261210-120003", Backend: "provider", Provider: "-flag"}},
		{"provider with tailcat", Session{ID: "20261210-120004", Backend: "provider", Provider: "foo", Transport: TransportTailcat, Addr: "tc12345678901234567890"}},
		{"host_key on tailcat", Session{ID: "20261210-120005", Backend: "grok", Transport: TransportTailcat, Addr: "tc12345678901234567890", HostKey: hk}},
		{"host_key garbage", Session{ID: "20261210-120006", Backend: "provider", Provider: "foo", Transport: TransportSSH, Addr: "10.0.0.5:22", HostKey: "not-a-key"}},
		{"host_key with comment", Session{ID: "20261210-120007", Backend: "provider", Provider: "foo", Transport: TransportSSH, Addr: "10.0.0.5:22", HostKey: hk + " comment"}},
		{"host_key with newline", Session{ID: "20261210-120008", Backend: "provider", Provider: "foo", Transport: TransportSSH, Addr: "10.0.0.5:22", HostKey: hk + "\n"}},
		{"provider wrong workdir", Session{ID: "20261210-120009", Backend: "provider", Provider: "foo", Repo: "o/repo", Workdir: "/workspace"}},
	}
	for _, tc := range bad {
		if err := tc.s.validate(); err == nil {
			t.Errorf("%s: validate accepted %+v", tc.name, tc.s)
		}
		if err := st.Save(&tc.s); err == nil {
			t.Errorf("%s: Save accepted %+v", tc.name, tc.s)
		}
	}
}
