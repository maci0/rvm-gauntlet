package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/session"
)

// TestAppClockInjection pins the deterministic clock seam: with Now fixed, sessionAge
// and the start-of-run timestamp are pure functions of the injected instant, and the
// nil-Now default still tracks the real wall clock.
func TestAppClockInjection(t *testing.T) {
	t.Parallel()
	fixed := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	app := &App{Now: func() time.Time { return fixed }, Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	if got := sessionAgeAt(app.now(), fixed.Add(-90*time.Minute)); got != 90*time.Minute {
		t.Errorf("injected age = %s, want 90m", got)
	}
	if got := sessionAgeAt(app.now(), fixed.Add(time.Hour)); got != 0 {
		t.Errorf("injected future age = %s, want 0 (clamped)", got)
	}
	if got := sessionAgeAt(fixed, fixed.Add(-2*time.Hour)); got != 2*time.Hour {
		t.Errorf("sessionAgeAt = %s, want 2h", got)
	}
	// Session ID derives only from the injected instant: same instant, same ID, byte-for-byte.
	if a, b := session.NewID(app.now()), session.NewID(fixed); a != b {
		t.Errorf("NewID(injected) = %s, want %s", a, b)
	}
	// Default (nil Now) still works and is near wall time.
	def := &App{}
	if d := def.now().Sub(time.Now()); d < -time.Minute || d > time.Minute {
		t.Errorf("default now skew = %s, want ~0", d)
	}
	// ls age column uses the injected clock, not time.Since.
	st := session.Store{Dir: t.TempDir()}
	created := fixed.Add(-3 * time.Hour)
	if err := st.Save(&session.Session{ID: "1207-150000", Backend: "ssh", Created: created}); err != nil {
		t.Fatal(err)
	}
	app.Store = st
	// list() probes backends, which for ssh is offline; age must still render from `fixed`.
	if err := app.list(t.Context()); err != nil {
		t.Fatal(err)
	}
	// sessionAgeAt rounds to the minute, so 3h renders exactly "3h0m" —
	// pin that one rendering (a looser "contains 3h" would also pass a
	// wrong 3-days/3-weeks age and hide an injected-clock regression).
	if out := app.Out.(*bytes.Buffer).String(); !strings.Contains(out, "3h0m") {
		t.Errorf("list output %q lacks exact injected 3h0m age", out)
	}
}

// TestNewDeployKeyDistinct: every session gets its own key pair.
func TestNewDeployKeyDistinct(t *testing.T) {
	t.Parallel()
	_, ua, err := newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	_, ub, err := newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	if ua == ub || ua == "" {
		t.Errorf("deploy keys collide or are empty: %q %q", ua, ub)
	}
}
