package retry

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// FuzzParseRetryAfter fuzzes the Retry-After header parser. The header is
// server-controlled (GitHub/grok/ntfy responses), so a huge delta-seconds
// value must not overflow time.Duration into a negative or wrapped wait,
// and a malformed value must degrade to 0 (caller's own backoff). The
// result must never be negative, and any positive result must be either
// the exact delta-seconds or the HTTP-date delta against now.
func FuzzParseRetryAfter(f *testing.F) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for _, s := range []string{
		"7",
		" 3 ",
		"0",
		"-5",
		"soon",
		now.Add(9 * time.Second).Format(http.TimeFormat),
		now.Add(-time.Minute).Format(http.TimeFormat),
		"9223372036854775807",
		"9223372036854775808",
		"99999999999999999999999999",
		"2562048",
		"Mon, 07 Dec 2026 10:00:09 GMT",
		"",
		"7\n8",
		"+12",
		"0x10",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, v string) {
		if len(v) > 512 {
			return
		}
		now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
		got := ParseRetryAfter(http.Header{"Retry-After": {v}}, now)
		if got < 0 {
			t.Fatalf("ParseRetryAfter(%q) = %v, want >= 0", v, got)
		}
		trimmed := strings.TrimSpace(v)
		if secs, err := strconv.Atoi(trimmed); err == nil {
			const maxSecs = int64(1<<63-1) / int64(time.Second)
			switch {
			case secs <= 0:
				if got != 0 {
					t.Fatalf("ParseRetryAfter(%q) = %v, want 0 for non-positive delta", v, got)
				}
			case int64(secs) > maxSecs:
				if want := time.Duration(maxSecs) * time.Second; got != want {
					t.Fatalf("ParseRetryAfter(%q) = %v, want capped %v", v, got, want)
				}
			default:
				if want := time.Duration(secs) * time.Second; got != want {
					t.Fatalf("ParseRetryAfter(%q) = %v, want %v", v, got, want)
				}
			}
			return
		}
		if neg, digits := isDeltaSeconds(trimmed); digits {
			// A pure-digit (optionally signed) delta past int range
			// is still a delta: positive caps at the duration
			// ceiling, negative is 0.
			const maxSecs = int64(1<<63-1) / int64(time.Second)
			want := time.Duration(maxSecs) * time.Second
			if neg {
				want = 0
			}
			if got != want {
				t.Fatalf("ParseRetryAfter(%q) = %v, want %v for overflowing delta", v, got, want)
			}
			return
		}
		if dt, err := http.ParseTime(trimmed); err == nil {
			want := max(dt.Sub(now), 0)
			if got != want {
				t.Fatalf("ParseRetryAfter(%q) = %v, want %v (http-date)", v, got, want)
			}
			return
		}
		if got != 0 {
			t.Fatalf("ParseRetryAfter(%q) = %v, want 0 for malformed value", v, got)
		}
	})
}
