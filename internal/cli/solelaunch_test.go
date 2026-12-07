package cli

import (
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// Only one launch per repo may boot tailcat from the repo's environment: another launch for the
// same repo still waiting for its address blocks it, a crashed (old) or finished one does not.
func TestSoleLaunch(t *testing.T) {
	now := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	st := session.Store{Dir: t.TempDir()}
	app := &App{Store: st, Now: func() time.Time { return now }}
	me := &session.Session{ID: "20261208-010000", Backend: "grok", Repo: "o/r", Created: now}
	if err := st.Save(me); err != nil {
		t.Fatal(err)
	}
	if !app.soleLaunch(me) {
		t.Fatal("alone: soleLaunch = false")
	}
	for _, o := range []*session.Session{
		{ID: "20261208-003000", Backend: "grok", Repo: "o/r", Created: now.Add(-bootWindow - time.Minute)},
		{ID: "20261208-005500", Backend: "grok", Repo: "o/r", Created: now.Add(-5 * time.Minute),
			Transport: session.TransportTailcat, Addr: "tc" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{ID: "20261208-005600", Backend: "grok", Repo: "o/other", Created: now.Add(-time.Minute)},
	} {
		if err := st.Save(o); err != nil {
			t.Fatal(err)
		}
	}
	if !app.soleLaunch(me) {
		t.Error("old, addressed and other-repo sessions block the boot terminal")
	}
	pending := &session.Session{ID: "20261208-005700", Backend: "grok", Repo: "o/r", Created: now.Add(-3 * time.Minute)}
	if err := st.Save(pending); err != nil {
		t.Fatal(err)
	}
	if app.soleLaunch(me) {
		t.Error("a pending launch for the same repo does not block the boot terminal")
	}
}
