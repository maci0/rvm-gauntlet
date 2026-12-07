package vm

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// TestCloseJoinsKeepalive: Close must return only after the keepalive
// goroutine exits. kaDone is the join signal the production Dial path
// wires; this hand-built VM mirrors it (production VMs get kaDone from
// Dial). A Close that returned while keepalive still ran would leak one
// goroutine (and its in-flight SendRequest) per closed connection.
func TestCloseJoinsKeepalive(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, key, _ := ed25519.GenerateKey(rand.Reader)
		signer, _ := ssh.NewSignerFromKey(key)
		cfg := &ssh.ServerConfig{NoClientAuth: true}
		cfg.AddHostKey(signer)
		_, _, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		// Answer keepalives so the loop keeps cycling until Close.
		for req := range reqs {
			_ = req.Reply(true, nil)
		}
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	cc, _, _, err := ssh.NewClientConn(conn, "test", &ssh.ClientConfig{
		User:            "t",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	v := &VM{ssh: ssh.NewClient(cc, nil, nil), done: make(chan struct{}), kaDone: make(chan struct{})}
	oldEvery, oldMisses := keepaliveEvery, keepaliveMisses
	keepaliveEvery, keepaliveMisses = 10*time.Millisecond, 1000
	defer func() { keepaliveEvery, keepaliveMisses = oldEvery, oldMisses }()
	go v.keepalive()

	closed := make(chan struct{})
	go func() {
		v.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}
	// Keepalive must have exited by the time Close returned.
	select {
	case <-v.kaDone:
	default:
		t.Fatal("keepalive goroutine still running after Close returned")
	}
	// A second Close is a no-op join, not a deadlock or panic.
	v.Close()
}
