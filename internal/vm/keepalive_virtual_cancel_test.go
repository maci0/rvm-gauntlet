package vm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// TestKeepaliveVirtualSleepCancelled pins the virtual-cadence helper
// lifecycle: helpers run on a context tied to the keepalive goroutine
// (and, per iteration, to the winning reply), so Close ends an abandoned
// helper instead of leaving it parked in a Background wait until its
// virtual deadline fires — one leaked goroutine per abandoned wait.
func TestKeepaliveVirtualSleepCancelled(t *testing.T) {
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
	oldEvery := keepaliveEvery
	keepaliveEvery = 10 * time.Millisecond
	defer func() { keepaliveEvery = oldEvery }()

	// A blocking virtual sleep: only ctx cancellation ends it. The
	// in-flight count is the leak witness — a Background helper stays
	// parked here forever after Close.
	var inflight atomic.Int32
	SetDialSleep(func(ctx context.Context, _ time.Duration) error {
		inflight.Add(1)
		defer inflight.Add(-1)
		<-ctx.Done()
		return ctx.Err()
	})
	defer SetDialSleep(nil)
	go v.keepalive()
	deadline := time.Now().Add(2 * time.Second)
	for inflight.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if inflight.Load() == 0 {
		t.Fatal("keepalive never started a virtual wait")
	}
	v.Close()
	deadline = time.Now().Add(2 * time.Second)
	for inflight.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if n := inflight.Load(); n != 0 {
		t.Fatalf("%d virtual-sleep helper(s) still parked after Close", n)
	}
}
