// Package textbound bounds untrusted text for display and error messages.
package textbound

import (
	"errors"
	"io"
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

// DrainCapBytes bounds how much of an HTTP error body is read-and-discarded
// after the snippet is taken, so the keep-alive connection can be reused
// instead of closed. Bodies larger than this are closed unread (the
// transport closes the connection; correct, just not reusable).
const DrainCapBytes = 1 << 20

// ReadSnippet reads up to max bytes from r for display, then drains up
// to DrainCapBytes more so r's connection can be reused. Returns the
// display bytes (untrimmed; callers truncate/trim as before).
func ReadSnippet(r io.Reader, max int64) []byte {
	b, _ := io.ReadAll(io.LimitReader(r, max))
	_, _ = io.Copy(io.Discard, io.LimitReader(r, DrainCapBytes))
	return b
}

// ErrOverflow reports that a BoundedWriter reached its cap.
var ErrOverflow = errors.New("output exceeds size limit")

// ErrorSnippetBytes caps a stderr display snippet.
const ErrorSnippetBytes = 64 << 10

// Writer adapts an io.Writer with a hard byte cap shared across calls.
type Writer struct {
	w   io.Writer
	rem int64
	err error
}

// Err returns the first error Write hit (ErrOverflow or the inner
// writer's), or nil. Callers whose success depends on the captured bytes
// must check it: os/exec may report a pipe-close exit instead of the
// copy error, which would silently pass truncated output off as success.
func (w *Writer) Err() error { return w.err }

// NewBoundedWriter wraps w so at most max bytes are accepted in total;
// max <= 0 means accept nothing. Bytes past the cap are rejected with
// ErrOverflow (the accepted prefix is still written).
func NewBoundedWriter(w io.Writer, max int64) *Writer {
	if max < 0 {
		max = 0
	}
	return &Writer{w: w, rem: max}
}

func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	allowed := p
	if int64(len(allowed)) > w.rem {
		allowed = allowed[:w.rem]
	}
	n, err := w.w.Write(allowed)
	w.rem -= int64(n)
	if w.rem < 0 {
		w.rem = 0
	}
	switch {
	case err != nil:
		w.err = err
	case len(allowed) > n:
		w.err = io.ErrShortWrite
	case len(allowed) < len(p):
		w.err = ErrOverflow
	}
	if w.err != nil {
		return len(allowed), w.err
	}
	return n, nil
}
