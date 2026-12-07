package backend

import (
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestParseHostRoundTrip: every host parseHost accepts must produce a session
// the store accepts and backendFor can re-parse. A spec accepted at launch
// but rejected by session validation would be persisted by Claim/Save only
// to fail Load later, stranding the session. Specs whose user part contains
// "@" (a@b@box) are rejected at parse time, since session validation rejects
// such users — accepting them would strand the session the same way.
func TestParseHostRoundTrip(t *testing.T) {
	t.Parallel()
	if _, _, err := parseHost("a@b@box"); err == nil {
		t.Error("parseHost(\"a@b@box\") accepted, want rejection: user \"a@b\" fails session validation")
	}
	for _, spec := range []string{"me@box", "box", "me@box:2222", "user@[2001:db8::1]:2200"} {
		user, addr, err := parseHost(spec)
		if err != nil {
			t.Errorf("parseHost(%q) = %v, want accepted", spec, err)
			continue
		}
		s := &session.Session{ID: "20261207-150405", Backend: "ssh", Transport: session.TransportSSH, Addr: addr, User: user}
		st := session.Store{Dir: t.TempDir()}
		if err := st.Save(s); err != nil {
			t.Errorf("session.Save rejects parseHost(%q) output user=%q addr=%q: %v", spec, user, addr, err)
			continue
		}
		if _, err := st.Load(s.ID); err != nil {
			t.Errorf("session.Load rejects parseHost(%q) output user=%q addr=%q: %v", spec, user, addr, err)
		}
		// Re-parse joined form the way backendFor (internal/cli) does.
		host := addr
		if user != "" {
			host = user + "@" + host
		}
		u2, a2, err := parseHost(host)
		if err != nil || u2 != user || a2 != addr {
			t.Errorf("re-parse of %q = user %q addr %q err %v, want %q/%q", host, u2, a2, err, user, addr)
		}
	}
}
