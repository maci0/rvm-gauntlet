package cli

import (
	"testing"
	"time"
)

// A session created in the future (clock stepped back after the run started) must not
// display a huge negative age.
func TestSessionAgeClampsFuture(t *testing.T) {
	t.Parallel()
	if got := sessionAge(time.Now().Add(time.Hour)); got != 0 {
		t.Errorf("sessionAge(future) = %s, want 0", got)
	}
	if got := sessionAge(time.Now().Add(-2 * time.Hour)); got < 119*time.Minute || got > 2*time.Hour {
		t.Errorf("sessionAge(-2h) = %s, want ~2h", got)
	}
	if got := sessionAge(time.Time{}); got <= 0 {
		t.Errorf("sessionAge(zero) = %s, want positive (corrupt value stays visible)", got)
	}
}
