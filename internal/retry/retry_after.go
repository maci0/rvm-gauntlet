package retry

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ParseRetryAfter reads an HTTP Retry-After header: delta-seconds, or an
// HTTP-date (RFC 9110 §10.2.3). Zero means absent, malformed, or already
// past; callers fall back to their own backoff. now is injected so the
// HTTP-date form stays testable without a real clock.
func ParseRetryAfter(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	// A hostile header must not overflow time.Duration into a
	// negative/wrapped wait: cap at the largest representable
	// whole seconds, so any positive delta stays positive.
	const maxSecs = int64(1<<63-1) / int64(time.Second)
	if negative, digits := isDeltaSeconds(v); digits {
		if negative {
			return 0
		}
		secs, err := strconv.Atoi(v)
		if err == nil && int64(secs) <= maxSecs {
			return time.Duration(secs) * time.Second
		}
		// A pure-digit delta past int range: Atoi reports ErrRange
		// (and a clamped value), so cap instead of falling through
		// to 0 — 0 reads as "no hint", retrying sooner than asked.
		return time.Duration(maxSecs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

// isDeltaSeconds reports whether v is a delta-seconds token (optional
// sign, then digits only) and whether it is negative. A signed or
// digit-shaped value that overflows int stays a delta; a date or
// garbage token does not.
func isDeltaSeconds(v string) (negative, digits bool) {
	s := v
	if s == "" {
		return false, false
	}
	if s[0] == '-' || s[0] == '+' {
		negative = s[0] == '-'
		s = s[1:]
		if s == "" {
			return false, false
		}
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false, false
		}
	}
	return negative, true
}

// After marks err retryable after at least d (the server's Retry-After):
// Do waits max(d, its backoff wait), still capped by Policy.Max when set.
// A nil err stays nil.
func After(err error, d time.Duration) error {
	if err == nil {
		return nil
	}
	if d <= 0 {
		return err
	}
	return afterError{err: err, delay: d}
}

type afterError struct {
	err   error
	delay time.Duration
}

func (e afterError) Error() string { return e.err.Error() }
func (e afterError) Unwrap() error { return e.err }
