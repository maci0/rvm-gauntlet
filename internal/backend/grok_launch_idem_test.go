package backend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestGrokLaunchRerunAdoptsRecordedAgent: re-running grok's launch on a
// session that already recorded an agent must not spawn a second cloud
// agent. grok cloud send has no idempotency key and counts against the
// plan limit, so a duplicate leaks a running VM the session file cannot
// name (s.Agent would hold only the newcomer).
func TestGrokLaunchRerunAdoptsRecordedAgent(t *testing.T) {
	s := &session.Session{ID: "20261207-150405", Backend: "grok", Agent: "agent-existing", Dir: t.TempDir()}
	// No grok binary is needed: the recorded-agent guard returns before
	// LookPath, so this succeeds even where the CLI is absent.
	if err := (grok{}).launchAt(context.Background(), s, "prompt", time.Now()); err != nil {
		t.Fatalf("launchAt with recorded agent: %v, want nil (adopt, no CLI call)", err)
	}
	if s.Agent != "agent-existing" {
		t.Fatalf("agent = %q, want unchanged agent-existing", s.Agent)
	}
}

// TestProvisionCloudRerunConverges: provisionCloud on an already-provisioned
// session (agent and address recorded) is a no-op — it must neither launch
// a second agent nor wait on a fresh ntfy topic the running agent never
// posts to. A fresh session still launches exactly once.
func TestProvisionCloudRerunConverges(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK) // poll finds no address; waits time out below
	}))
	defer srv.Close()
	notify := &ntfy.Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: time.Millisecond}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me"
	old := AddressTimeout
	AddressTimeout = 20 * time.Millisecond
	defer func() { AddressTimeout = old }()

	launched := 0
	launch := func(_ context.Context, s *session.Session, _ string) error {
		launched++
		s.Agent = "agent-new"
		return nil
	}
	env := Env{PubKey: key, Notify: notify, Log: &bytes.Buffer{}}

	// Already provisioned: no launch, no wait, agent and address intact.
	s := &session.Session{ID: "20261207-150405", Backend: "grok", Agent: "agent-existing",
		Transport: session.TransportTailcat, Addr: "tcAAAAAAAAAAAAAAAAAAAAAA", Dir: t.TempDir()}
	if err := provisionCloud(context.Background(), fakeCloud{}, s, env, 540, launch); err != nil {
		t.Fatalf("provisionCloud rerun on provisioned session: %v, want nil", err)
	}
	if launched != 0 {
		t.Fatalf("rerun launched %d times, want 0 (adopt recorded agent)", launched)
	}
	if s.Agent != "agent-existing" || s.Addr != "tcAAAAAAAAAAAAAAAAAAAAAA" {
		t.Fatalf("rerun mutated session: agent=%q addr=%q, want unchanged", s.Agent, s.Addr)
	}

	// Fresh session: launches exactly once (the wait then times out, which
	// is this test's stub topic behaviour, not a launch failure).
	s2 := &session.Session{ID: "20261207-150406", Backend: "grok", Dir: t.TempDir()}
	_ = provisionCloud(context.Background(), fakeCloud{}, s2, env, 540, launch)
	if launched != 1 {
		t.Fatalf("fresh provision launched %d times, want 1", launched)
	}
	if s2.Agent != "agent-new" {
		t.Fatalf("fresh agent = %q, want agent-new recorded by launch", s2.Agent)
	}
}
