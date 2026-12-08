// Package sshtest runs an in-process SSH server for tests: it accepts one client key and runs each exec
// request with bash -c in a given home directory, like a login shell on a real server would.
package sshtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Server is a running test server.
type Server struct {
	Addr    string     // 127.0.0.1:port
	HostKey ssh.Signer // the server's host key
	Home    string     // HOME for the commands it runs
	conns   atomic.Int64
}

// Conns reports accepted SSH connections so far: a pin for
// dial-count regressions (one probe must not become two dials).
func (s *Server) Conns() int64 { return s.conns.Load() }

// Start serves until the test ends. The client key it accepts is written to clientHome/.ssh/id_ed25519
// and the server's host key to clientHome/.ssh/known_hosts.
func Start(t *testing.T, clientHome, serverHome string) *Server {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authorized, err := ssh.NewPublicKey(clientPub)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Addr: ln.Addr().String(), HostKey: hostKey, Home: serverHome}

	sshDir := filepath.Join(clientHome, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(clientPriv, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sshDir, "id_ed25519"), pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(s.Addr)
	line := "[" + host + "]:" + port + " " + string(ssh.MarshalAuthorizedKey(hostKey.PublicKey()))
	if err := os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(authorized.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("unknown key")
		},
	}
	cfg.AddHostKey(hostKey)
	var wg sync.WaitGroup
	t.Cleanup(func() { ln.Close(); wg.Wait() })
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.conns.Add(1)
			wg.Go(func() { s.serve(conn, cfg) })
		}
	})
	return s
}

func (s *Server) serve(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs) // answers keepalives with false, which still counts as alive
	// done closes when the client disconnects (chans exhausted). Session
	// kill watchers key off it: the per-channel reqs channel alone is not
	// closed promptly on hangup, and a session waiting on its child while
	// holding the channel open would deadlock cleanup (the child keeps
	// writing to a channel nobody closes) — real sshd kills the child on
	// hangup, so the double must too.
	done := make(chan struct{})
	var wg sync.WaitGroup
	var acceptWg sync.WaitGroup
	acceptWg.Go(func() {
		for nc := range chans {
			if nc.ChannelType() != "session" {
				_ = nc.Reject(ssh.UnknownChannelType, "session only")
				continue
			}
			ch, creqs, err := nc.Accept()
			if err != nil {
				continue
			}
			wg.Go(func() { s.session(ch, creqs, done) })
		}
		close(done)
	})
	acceptWg.Wait()
	wg.Wait()
}

// session handles exec requests only; tests do not open PTYs.
func (s *Server) session(ch ssh.Channel, reqs <-chan *ssh.Request, hangup <-chan struct{}) {
	defer ch.Close()
	for req := range reqs {
		if req.Type != "exec" || len(req.Payload) < 4 {
			_ = req.Reply(false, nil)
			continue
		}
		cmdline := string(req.Payload[4:])
		_ = req.Reply(true, nil)
		cmd := exec.Command("bash", "-c", cmdline)
		cmd.Dir = s.Home
		cmd.Env = []string{"HOME=" + s.Home, "PATH=" + os.Getenv("PATH"), "SHELL=/bin/bash"}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = ch, ch, ch.Stderr()
		setPgid(cmd)
		// A client that disconnects mid-command must not leave the child running:
		// kill it when the channel closes, like a real sshd would on hangup.
		// Group kill: a grandchild inherits ch as its stdout/stderr pipe;
		// killing only bash leaves it holding the copy goroutines (and
		// Wait) past the client's hangup — the pin this watcher exists to
		// prevent.
		killTree := func() {
			if cmd.Process == nil {
				return
			}
			if err := killGroup(cmd.Process.Pid); err != nil {
				_ = cmd.Process.Kill()
			}
		}
		status := uint32(0)
		err := cmd.Start()
		if err == nil {
			done := make(chan struct{})
			var wg sync.WaitGroup
			wg.Go(func() {
				select {
				case <-reqs:
					_ = ch.Close()
					killTree()
				case <-hangup:
					// Client gone: close the channel so the child's stdout/stderr
					// copies fail at once and Wait returns, then kill it (a
					// killed child whose copy goroutine is still blocked writing
					// to a dead channel would otherwise pin Wait forever).
					_ = ch.Close()
					killTree()
				case <-done:
				}
			})
			err = cmd.Wait()
			close(done)
			wg.Wait()
		}
		if err != nil {
			status = 255
			if ee, ok := errors.AsType[*exec.ExitError](err); ok {
				status = uint32(ee.ExitCode())
			}
		}
		_, _ = ch.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, status))
		return
	}
}
