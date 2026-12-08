package backend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestGrokBootWarningRedactsLog pins the privacy rule for intermediate
// backend warnings: env.Log is cli's Err (shareable stderr, pasted into bug
// reports), so a provider-shaped error must not carry the username-bearing
// home path or forge lines — the same SingleLine+RedactHome shaping cli
// applies to every intermediate print. The boot warning is the reachable
// instance: bootTailcat fails at the env RPC (grok login read), Grok
// Provision warns and launches on without it.
func TestGrokBootWarningRedactsLog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldToken := rpcToken
	rpcToken = func() (string, error) {
		return "", &os.PathError{Op: "open", Path: filepath.Join(home, ".grok", "auth.json"), Err: errors.New("no such file\nforged line")}
	}
	t.Cleanup(func() { rpcToken = oldToken })
	oldEndpoint := rpcEndpoint
	t.Cleanup(func() { rpcEndpoint = oldEndpoint })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	rpcEndpoint = srv.URL + "/"
	rpcHTTPClient = srv.Client()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "grok"), []byte("#!/bin/sh\nprintf '{\"bcId\":\"agent1\"}\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	oldTimeout := addressTimeout
	addressTimeout = 20 * time.Millisecond
	t.Cleanup(func() { addressTimeout = oldTimeout })

	ntfySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(ntfySrv.Close)
	log := &bytes.Buffer{}
	s := &session.Session{ID: "20261208-120000", Backend: "grok", Repo: "o/r", Dir: t.TempDir(), Topic: "rvm-abc"}
	env := Env{
		PubKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
		Log:    log, BootTailcat: func() bool { return true },
		Notify: &ntfy.Client{Base: ntfySrv.URL + "/", HTTP: ntfySrv.Client(), PollEvery: time.Millisecond},
	}
	_ = (grok{}).Provision(context.Background(), s, env)
	got := log.String()
	if !strings.Contains(got, "tailcat will not start at boot") {
		t.Fatalf("boot warning missing; log:\n%s", got)
	}
	if strings.Contains(got, home) {
		t.Errorf("boot warning leaks home path %q:\n%s", home, got)
	}
	if strings.Contains(got, "\nforged line") || strings.Contains(got, "\x1b[") {
		t.Errorf("boot warning carries raw peer text:\n%s", got)
	}
}
