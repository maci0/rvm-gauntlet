package vm

import (
	"context"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestDialViaAgentOnlyKey proves the agent path end to end: with no usable key file, auth()
// hands signing to the ssh-agent, and the agent connection must stay open through the
// handshake. Closing it when the signers were snapshotted left signers that fail signing
// with "use of closed network connection", so agent-only logins could never authenticate.
func TestDialViaAgentOnlyKey(t *testing.T) {
	_, s := setup(t) // sshtest wrote the test client key under HOME/.ssh/id_ed25519

	// Serve the same private key through an in-process agent on a unix socket.
	keyPEM, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".ssh", "id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		t.Fatal("test client key is not PEM")
	}
	priv, err := ssh.ParseRawPrivateKey(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(os.TempDir(), "rvm-agent-test.sock") // unix sockets cap paths at ~108 bytes; TempDir() can exceed it
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = os.Remove(sock) })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_ = agent.ServeAgent(kr, conn)
				_ = conn.Close()
			}()
		}
	}()

	// No usable key file: auth must come from the agent alone.
	t.Setenv("RVM_SSH_KEY", filepath.Join(t.TempDir(), "no-such-key"))
	t.Setenv("SSH_AUTH_SOCK", sock)
	if err := HasUsableKey(); err != nil {
		t.Fatalf("HasUsableKey via agent: %v", err)
	}
	v, err := Dial(context.Background(), &session.Session{ID: "t", Transport: session.TransportSSH, Addr: s.Addr, User: "tester"})
	if err != nil {
		t.Fatalf("Dial via agent-only key: %v", err)
	}
	defer v.Close()
	if out, err := v.OutputCtx(context.Background(), "echo ok"); err != nil || out != "ok" {
		t.Errorf("Output via agent-only key = %q, %v", out, err)
	}
}
