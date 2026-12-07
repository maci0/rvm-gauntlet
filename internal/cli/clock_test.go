package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestAppClockInjection pins the deterministic clock seam: with Now fixed, sessionAge
// and the start-of-run timestamp are pure functions of the injected instant, and the
// nil-Now default still tracks the real wall clock.
func TestAppClockInjection(t *testing.T) {
	t.Parallel()
	fixed := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	app := &App{Now: func() time.Time { return fixed }, Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}
	if got := app.sessionAge(fixed.Add(-90 * time.Minute)); got != 90*time.Minute {
		t.Errorf("injected age = %s, want 90m", got)
	}
	if got := app.sessionAge(fixed.Add(time.Hour)); got != 0 {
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
	_ = app.list(t.Context())
	if !strings.Contains(app.Out.(*bytes.Buffer).String(), "3h0m") && !strings.Contains(app.Out.(*bytes.Buffer).String(), "180m") {
		// Duration String() for 3h is "3h0m0s"->Rounded to minute prints "3h0m"; accept either form.
		if out := app.Out.(*bytes.Buffer).String(); !strings.Contains(out, "3h") {
			t.Errorf("list output %q lacks injected 3h age", out)
		}
	}
}

// TestAppDeterministicSeams pins the single-seed replay contract: with App.Now
// fixed and App.KeyReader seeded, two keys are byte-identical; a different seed
// differs; nil KeyReader (production) still yields distinct crypto keys. The
// Env.Now/TopicReader wiring is covered in backend (topic_env/trust tests).
func TestAppDeterministicSeams(t *testing.T) {
	t.Parallel()
	seed := bytes.Repeat([]byte{0x07}, 64)
	app := &App{KeyReader: bytes.NewReader(seed)}
	p1, u1, err := app.newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	app2 := &App{KeyReader: bytes.NewReader(seed)}
	p2, u2, err := app2.newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	if string(p1) != string(p2) || u1 != u2 {
		t.Errorf("seeded deploy keys differ:\n%s %s\n%s %s", p1, u1, p2, u2)
	}
	other := &App{KeyReader: bytes.NewReader(bytes.Repeat([]byte{0x08}, 64))}
	if _, u3, err := other.newDeployKey("1207-150000"); err != nil || u3 == u1 {
		t.Errorf("different seed gave same pub %q err=%v", u3, err)
	}
	_ = io.Discard
	// Nil reader: production crypto keys differ per call.
	a, b := &App{}, &App{}
	_, ua, _ := a.newDeployKey("1207-150000")
	_, ub, _ := b.newDeployKey("1207-150000")
	if ua == ub || ua == "" {
		t.Errorf("nil-reader keys collide or empty: %q %q", ua, ub)
	}
}
