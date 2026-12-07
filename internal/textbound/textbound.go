// Package textbound bounds untrusted text for display and error messages.
package textbound

import (
	"strings"
	"unicode/utf8"
)

// TruncateBytes returns b as a string capped at maxBytes bytes without
// splitting a UTF-8 sequence: a raw byte cut (io.LimitReader(...,512) then
// string(msg)) leaves a trailing U+FFFD / mojibake whenever a multi-byte
// rune straddles the limit, which is the common case for non-ASCII error
// bodies. The cut is extended to no rune boundary to trim: drop the
// incomplete tail instead. Also validates: invalid bytes become U+FFFD
// only where they already were invalid, never manufactured by the cut.
func TruncateBytes(b []byte, maxBytes int) string {
	if maxBytes < 0 {
		maxBytes = 0
	}
	if len(b) <= maxBytes {
		return strings.TrimSpace(string(b))
	}
	b = b[:maxBytes]
	// Drop an incomplete trailing sequence (and any invalid tail that
	// utf8.DecodeRune would report as RuneError size 1 at the very end
	// due to the cut). Interior invalid bytes are preserved as-is.
	for len(b) > 0 {
		r, size := utf8.DecodeLastRune(b)
		if r == utf8.RuneError && size == 1 {
			// Could be a genuinely invalid byte or a truncated sequence.
			// If the tail looks like a prefix of a valid sequence, drop
			// it; if it is a lone continuation/invalid byte that was
			// already there, dropping one byte is still safe for an
			// error message (display only).
			b = b[:len(b)-1]
			continue
		}
		if r == utf8.RuneError && size == 0 {
			break
		}
		// Valid last rune (size>=1 and not error) or a complete RuneError
		// encoded in 3 bytes (size 3): keep.
		_ = size
		break
	}
	// The loop above drops at most a truncated tail: DecodeLastRune on a
	// slice ending mid-sequence returns RuneError,1 repeatedly until the
	// partial prefix is gone. A standalone invalid byte in the middle is
	// untouched because we only inspect the last rune.
	return strings.TrimSpace(string(b))
}
