package backend

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestAgyStatusLogClassification: agy.Status decides Refused/Failed/Running
// from the session log after confirming the tmux session exists. Without
// these cases a swapped/removed marker check (e.g. RESOURCE_EXHAUSTED
// reported as Running, or "Failed to send message" reported as Refused)
// passes the tmux-only tests while ls/status lies to the user. The
// log-tail reader is pinned separately; here the full Status mapping is.
func TestAgyStatusLogClassification(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	a := agy{}
	// tmux stub that always reports the session present (exit 0).
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(cache, "rvm-gauntlet", "agy"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeLog := func(body string) {
		t.Helper()
		if err := os.WriteFile(agyLogPath(s), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeLog("RESOURCE_EXHAUSTED: limit of 15 running environments\n")
	if got := a.Status(context.Background(), s); got != Refused {
		t.Errorf("Status(RESOURCE_EXHAUSTED log) = %q, want %q", got, Refused)
	}
	writeLog("Failed to send message: boom\n")
	if got := a.Status(context.Background(), s); got != Failed {
		t.Errorf("Status(Failed to send message log) = %q, want %q", got, Failed)
	}
	// Refusal takes precedence when both markers appear: it is checked first.
	writeLog("Failed to send message\nRESOURCE_EXHAUSTED\n")
	if got := a.Status(context.Background(), s); got != Refused {
		t.Errorf("Status(both markers) = %q, want %q (refusal checked first)", got, Refused)
	}
	writeLog("all quiet\n")
	if got := a.Status(context.Background(), s); got != Running {
		t.Errorf("Status(clean log) = %q, want %q", got, Running)
	}
	// Missing log after a live tmux session is Unknown, never Running:
	// Status cannot distinguish a dead agent from an unread log.
	if err := os.Remove(agyLogPath(s)); err != nil {
		t.Fatal(err)
	}
	if got := a.Status(context.Background(), s); got != Unknown {
		t.Errorf("Status(missing log, live tmux) = %q, want %q", got, Unknown)
	}
}

// TestAgyReleaseAbsentSessionRemovesLog: Release's only local side effect
// besides kill-session is removing the agy log; with no tmux session it
// must still remove it (a stale log would resurrect Refused/Failed on a
// later Status once a new session reuses the ID) and return nil.
func TestAgyReleaseAbsentSessionRemovesLog(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	a := agy{}
	stubTmux(t, 1) // has-session exits 1: absent
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(cache, "rvm-gauntlet", "agy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agyLogPath(s), []byte("RESOURCE_EXHAUSTED\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Release(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agyLogPath(s)); !os.IsNotExist(err) {
		t.Errorf("Release left the agy log behind (stat err = %v); a reused ID would inherit its refusal marker", err)
	}
	// kill-session path: session present, Release must kill it. The stub
	// exits 0 for every call, so has-session and kill-session both pass;
	// assert the log is gone and no error surfaces.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := os.WriteFile(agyLogPath(s), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.Release(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agyLogPath(s)); !os.IsNotExist(err) {
		t.Errorf("Release (kill path) left the agy log behind (stat err = %v)", err)
	}
}
