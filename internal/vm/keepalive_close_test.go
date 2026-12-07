package vm

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

type fakeTunnel struct{ closed atomic.Bool }

func (f *fakeTunnel) Close() { f.closed.Store(true) }

// TestKeepaliveCloseReleasesTunnel pins the keepalive teardown: after repeated
// unanswered keepalives the full Close (SSH + tunnel) runs, not a bare ssh.Close
// that would leave the WireGuard tunnel up. The caller's Close after that
// teardown (attach's lost-connection path) must not panic on a closed channel.
func TestKeepaliveCloseReleasesTunnel(t *testing.T) {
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
		// Hold the connection open without answering global requests: the
		// server must not discard them (ssh.DiscardRequests would answer).
		_, key, _ := ed25519.GenerateKey(rand.Reader)
		signer, _ := ssh.NewSignerFromKey(key)
		cfg := &ssh.ServerConfig{NoClientAuth: true}
		cfg.AddHostKey(signer)
		go func() {
			_, _, _, _ = ssh.NewServerConn(conn, cfg)
		}()
		time.Sleep(10 * time.Second)
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	tun := &fakeTunnel{}
	cc, _, _, err := ssh.NewClientConn(conn, "test", &ssh.ClientConfig{
		User:            "t",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	v := &VM{tc: tun, ssh: ssh.NewClient(cc, nil, nil), done: make(chan struct{})}
	oldEvery, oldMisses := keepaliveEvery, keepaliveMisses
	keepaliveEvery, keepaliveMisses = 20*time.Millisecond, 2
	defer func() { keepaliveEvery, keepaliveMisses = oldEvery, oldMisses }()
	go v.keepalive()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tun.closed.Load() {
			v.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	v.Close()
	t.Fatal("tunnel not released after keepalive misses")
}
