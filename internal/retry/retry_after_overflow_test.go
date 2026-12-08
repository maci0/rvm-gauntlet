package retry

import (
	"net/http"
	"testing"
	"time"
)

// A delta-seconds value too large for int must cap at the largest
// representable duration, not fall through to 0 (absent/malformed):
// ParseRetryAfter's own contract says a hostile header must stay
// positive, and callers treat 0 as "no hint" and retry sooner than
// the server asked. The cap value matches the in-range overflow cap.
func TestParseRetryAfterOverflowCaps(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	const maxSecs = int64(1<<63-1) / int64(time.Second)
	want := time.Duration(maxSecs) * time.Second
	for _, v := range []string{
		"9223372036854775807",  // max int64 seconds: caps in-range
		"9223372036854775808",  // max int64 + 1: Atoi overflows
		"99999999999999999999", // far past int64
		"18446744073709551615", // max uint64
	} {
		if got := ParseRetryAfter(http.Header{"Retry-After": {v}}, now); got != want {
			t.Errorf("ParseRetryAfter(%q) = %v, want capped %v", v, got, want)
		}
	}
	// A negative overflow is not a positive hint: still 0.
	if got := ParseRetryAfter(http.Header{"Retry-After": {"-99999999999999999999"}}, now); got != 0 {
		t.Errorf("ParseRetryAfter(negative overflow) = %v, want 0", got)
	}
}
