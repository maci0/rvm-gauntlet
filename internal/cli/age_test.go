package cli

import (
	"testing"
	"time"
)

// A session created in the future (clock stepped back after the run started) must not
// display a huge negative age.
func TestSessionAgeClampsFuture(t *testing.T) {
	t.Parallel()
	if got := sessionAgeAt(time.Now(), time.Now().Add(time.Hour)); got != 0 {
		t.Errorf("sessionAgeAt(future) = %s, want 0", got)
	}
	if got := sessionAgeAt(time.Now(), time.Now().Add(-2*time.Hour)); got < 119*time.Minute || got > 2*time.Hour {
		t.Errorf("sessionAgeAt(-2h) = %s, want ~2h", got)
	}
	if got := sessionAgeAt(time.Now(), time.Time{}); got != 0 {
		t.Errorf("sessionAgeAt(zero) = %s, want 0 (unknown instant, not the saturated ~292y Sub(zero))", got)
	}
	if got := (&App{}).sessionAge(time.Time{}); got != 0 {
		t.Errorf("sessionAge(zero) = %s, want 0 (unknown instant, not a fabricated ~292y age)", got)
	}
	// A genuinely old instant still shows a large age, not clamped to zero.
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := sessionAgeAt(time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC), old); got < 25*365*24*time.Hour {
		t.Errorf("sessionAgeAt(old) = %s, want >25y", got)
	}
}
