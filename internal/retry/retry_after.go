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
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0
		}
		// A hostile header must not overflow time.Duration into a
		// negative/wrapped wait: cap at the largest representable
		// whole seconds, so any positive delta stays positive.
		const maxSecs = int64(1<<63-1) / int64(time.Second)
		if int64(secs) > maxSecs {
			return time.Duration(maxSecs) * time.Second
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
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
