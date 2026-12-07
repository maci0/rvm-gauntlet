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
	// Drop a truncated (or invalid) tail byte at a time; interior bytes
	// are untouched. Looping is needed because DecodeLastRune reports a
	// mid-sequence cut as RuneError,1 repeatedly until the prefix is gone.
	for len(b) > 0 {
		r, size := utf8.DecodeLastRune(b)
		if r != utf8.RuneError || size != 1 {
			break
		}
		b = b[:len(b)-1]
	}
	return strings.TrimSpace(string(b))
}
