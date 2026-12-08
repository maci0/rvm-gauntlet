// Package textbound bounds untrusted text for display and error messages,
// renders local paths and filesystem errors for shareable text
// (DisplayPath/RedactFSErr) without leaking a username-bearing $HOME, and
// resolves $HOME (HomeDir) for every layer above it.
package textbound

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// TruncateBytes returns b as a string capped at maxBytes bytes without
// splitting a UTF-8 sequence: a raw byte cut (io.LimitReader(...,512) then
// string(msg)) leaves a trailing U+FFFD / mojibake whenever a multi-byte
// rune straddles the limit, which is the common case for non-ASCII error
// bodies. The cut is extended to no rune boundary to trim: drop the
// incomplete tail instead. Also validates: invalid bytes become U+FFFD
// only where they already were invalid, never manufactured by the cut.
// Control characters are stripped first: an untrusted error body is later
// printed to the operator terminal and into logs, so ESC/CSI/OSC sequences
// (clear screen, hyperlinks, title spoofing, OSC 52 clipboard writes) and
// embedded CR/LF log-line breaks must not survive into that output. The
// result is trimmed of surrounding space. Interior invalid bytes become
// U+FFFD (one per invalid byte) before the cut, so the result is always
// valid UTF-8: the same lossy-visible rule DisplayPath applies to shareable
// paths, and the error strings built from this text are pasted into bug
// reports. Without it a peer body of raw 0xFF bytes reached the terminal
// verbatim (mojibake), and whether it was replaced depended on whether any
// control happened to be present to trigger the remapping path.
func TruncateBytes(b []byte, maxBytes int) string {
	if maxBytes < 0 {
		maxBytes = 0
	}
	b = stripControls(b)
	return strings.TrimSpace(truncateBytes(b, maxBytes))
}

// Snippet returns s as a display string with C0/C1 controls (except tab/newline),
// CR, and bidi/format runes replaced by U+FFFD, for text that reaches the
// operator's terminal/log from an untrusted peer (remote stderr, provider CLI
// output). Use instead of TrimSpace on such bytes: TrimSpace trims ends only
// and leaves interior ESC/OSC intact. The bidi/format set matches
// stripControls/dropRune (TruncateBytes): a "gnop" wrapped in U+202E must not
// reach the terminal through this path either. Callers that parse the result
// (grok launch) must parse the raw output instead — a U+FFFD for CR would
// glue onto the last JSON line and fail the parse. Invalid UTF-8 bytes are
// replaced with U+FFFD as well (one per invalid byte): without it the fast
// path returned raw peer bytes verbatim whenever no control was present,
// while the remapping path (strings.Map) silently converted them — same
// input class, two different encodings depending on an unrelated byte.
func Snippet(s string) string { return strings.TrimSpace(stripControlsString(s)) }

// HasControl reports whether s carries a C0/C1 control or an invisible
// format rune (isFormat minus variation selectors: a legit emoji branch/user
// token can carry U+FE0F). One home for the rule session field validation,
// gitrepo's branch gate and vm's TERM check all apply to operator-chosen
// values that reach remote shell commands, paths, or a pty request: a
// crafted value smuggling bidi/zero-width/format runes past display and log
// review into those sinks must be refused identically everywhere, or the
// copies drift (vm's TERM check once lacked the format half entirely).
// U+2028/U+2029, U+034F, U+115F/U+1160, U+17B4/U+17B5 and the annotation
// controls are included (isFormat); callers that also refuse whitespace
// check unicode.IsSpace separately.
func HasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) || isFormat(r) && !(r >= 0xfe00 && r <= 0xfe0f) && !(r >= 0xe0100 && r <= 0xe01ef) {
			return true
		}
	}
	return false
}

// IsHex reports whether s is nonempty and all hex digits: the one hex test
// session.Base (7..64 digits) and cmds' SHA filter (exactly 40) share.
func IsHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range []byte(s) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// stripControlsString is the string counterpart of stripControls ([]byte,
// below): it replaces C0/C1 controls except tab/newline, CR, bidi/format
// runes, and invalid UTF-8 bytes with U+FFFD rather than dropping them,
// because Snippet callers split/parse the result by line. Go has no
// overloading, hence the name.
func stripControlsString(s string) string {
	if strings.IndexFunc(s, isControl) < 0 && utf8.ValidString(s) {
		return s
	}
	// Invalid bytes become U+FFFD here, one per invalid byte:
	// Snippet("\xffok") must not pass invalid UTF-8 through verbatim while
	// Snippet("ok\xff\x1b[31m") is valid — same sink, one encoding.
	var b strings.Builder
	b.Grow(len(s))
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 {
			// Invalid byte (or a genuine U+FFFD, which decodes as
			// size 3, so it is not rewritten here): replace with
			// U+FFFD, matching Map's behaviour on the old path.
			b.WriteRune(utf8.RuneError)
			s = s[1:]
			continue
		}
		if isControl(r) {
			b.WriteRune(utf8.RuneError)
		} else {
			b.WriteString(s[:size])
		}
		s = s[size:]
	}
	return b.String()
}

func isControl(r rune) bool {
	return (r < 0x20 && r != '\t' && r != '\n') || (r >= 0x7f && r <= 0x9f) || isFormat(r)
}

// SingleLine returns s with control/bidi/format runes replaced by U+FFFD and
// newlines collapsed to spaces, through Snippet. Errors and shareable
// messages include interior operator-chosen text (env paths, CLI banners,
// remote subjects) and may be wrapped with %w and printed far from the
// sink, so the boundary that renders them must not leave a raw embedded
// newline free to forge a second log line, nor terminal escapes free to
// repaint the terminal. Snippet alone keeps newlines (callers that split
// by line need them); this one is only for single-line display.
func SingleLine(s string) string {
	// Snippet trimmed only the ends before newlines were collapsed, so a
	// newline at an edge became a stray leading/trailing space.
	return strings.TrimSpace(strings.NewReplacer("\n", " ").Replace(Snippet(s)))
}

// TrimEnvToken trims surrounding Unicode whitespace and invisible
// format runes from a non-path env/flag token: backend names, GH
// tokens, TERM.
// Path envs keep the ASCII-only trim (a leading NBSP is a real path
// character there); a token has no such legitimate space, and an
// NBSP-padded backend name or BOM-prefixed token silently failed as
// unknown while the ASCII-padded spelling worked.
func TrimEnvToken(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || isFormat(r) })
}

// isFormat reports runes that can spoof displayed text without being visible:
// the same set dropRune drops, shared so Snippet and TruncateBytes cannot
// diverge. ZWJ (U+200D) inside emoji sequences is dropped here too, as it
// already is by TruncateBytes: display snippets are error text, not identifiers.
//
// Beyond Cf (bidi/zero-width/BOM), the set covers the invisible runes the
// older ranges missed and that IDNA/terminal renderers silently drop or
// treat as breaks: U+034F (combining grapheme joiner, Mn), U+115F/U+1160
// (Hangul fillers, Lo but blank), U+17B4/U+17B5 (Khmer inherent aq/aa, Mn),
// U+180E (Mongolian vowel separator, Cf — already in unicode.Cf, listed
// for parity with session.hasControl), U+2065 (unassigned, reserved in the
// U+2060 block), variation selectors U+FE00–U+FE0F and U+E0100–U+E01EF
// (Mn; invisible apart from emoji presentation, which error snippets do
// not preserve), and the line/paragraph separators U+2028/U+2029 (Zl/Zp):
// interior ones forge a second visual/log line exactly like LF, so
// SingleLine must replace them rather than TrimSpace only at the ends.
//
// Remaining Cf ranges the older set missed are included whole: Arabic
// number/head marks (U+0600–U+0605, U+06DD, U+070F, U+0890–U+0891,
// U+08E2), shorthand/musical format (U+1BCA0–U+1BCA3, U+1D173–U+1D182),
// and the tag characters (U+E0001, U+E0020–U+E007F) — all invisible in
// identifiers and error text, and all dropped by IDNA mapping (so a host
// or user carrying one aliases onto the spelling without it). Mongolian
// free variation selectors (U+180B–U+180D, U+180F, Mn) are included for
// the same reason: IDNA drops them ("bo\u180bcher" maps to
// "bocher.example"), so two spellings collapse onto one A-label. Callers
// that keep variation selectors for emoji (HasControl's exception) only
// exempt FE00–FE0F/E0100–E01EF, so the Mongolian selectors are refused
// there too — no legit emoji sequence uses them.
func isFormat(r rune) bool {
	return r == 0xad || r == 0x061c || r == 0x034f || r == 0x115f || r == 0x1160 ||
		r == 0x17b4 || r == 0x17b5 || r == 0x180e ||
		(r >= 0x200b && r <= 0x200f) ||
		(r >= 0x2028 && r <= 0x2029) ||
		(r >= 0x202a && r <= 0x202e) || (r >= 0x2060 && r <= 0x206f) ||
		(r >= 0xfe00 && r <= 0xfe0f) ||
		r == 0xfeff || (r >= 0xe0100 && r <= 0xe01ef) ||
		(r >= 0xfff9 && r <= 0xfffb) ||
		(r >= 0x0600 && r <= 0x0605) || r == 0x06dd || r == 0x070f ||
		(r >= 0x0890 && r <= 0x0891) || r == 0x08e2 ||
		(r >= 0x180b && r <= 0x180d) || r == 0x180f ||
		(r >= 0x1bca0 && r <= 0x1bca3) || (r >= 0x1d173 && r <= 0x1d182) ||
		r == 0xe0001 || (r >= 0xe0020 && r <= 0xe007f)
}

// isBlankRune reports runes that contribute no visible text for LastLine's
// blank test: Unicode spaces (TrimSpace's set) plus format/invisible runes
// (isFormat) and C0/C1 controls. A trailing line holding only U+200B or
// U+034F is blank, not a JSON line; TrimSpace alone kept it and the parse
// then failed on invisible text.
func isBlankRune(r rune) bool {
	return isFormat(r) || (r < 0x20) || (r >= 0x7f && r <= 0x9f) || unicode.IsSpace(r)
}

// isGraphemeTailRune reports runes that only extend the preceding base:
// combining marks (Mn/Me/Mc), Hangul Jamo vowel/trailing consonants, and
// emoji skin-tone modifiers. ZWJ/variation selectors never reach here
// (stripControls dropped them), so a cut ZWJ sequence is already split by
// design and this only avoids stranding a base half-rune. Known ceiling:
// a cut landing after an Indic virama (linker) keeps the dangling
// base+virama half-conjunct (UAX #29 GB9c would drop it); fixing that
// needs the Indic_Conjunct_Break=Linker table, which neither the stdlib
// unicode tables nor x/text expose, so it waits for an authoritative
// table source rather than a hand-copied one.
func isGraphemeTailRune(r rune) bool {
	// Hangul vowel/trailing jamo, emoji skin-tone modifiers.
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) ||
		(r >= 0x1160 && r <= 0x11ff) || (r >= 0x1f3fb && r <= 0x1f3ff)
}

func truncateBytes(b []byte, maxBytes int) string {
	if len(b) <= maxBytes {
		return string(b)
	}
	// Cut at a rune boundary first: DecodeLastRune reports a mid-sequence
	// cut as RuneError,1 repeatedly until the incomplete tail is gone.
	cut := b[:maxBytes]
	for len(cut) > 0 {
		r, size := utf8.DecodeLastRune(cut)
		if r != utf8.RuneError || size != 1 {
			break
		}
		cut = cut[:len(cut)-1]
	}
	// A rune-boundary cut can still land inside a grapheme cluster, and
	// the following rune alone decides whether the kept tail is whole:
	// 511*"a" + "e" (+U+0301 in the full input) at max 512 kept a bare
	// "e" — a different letter — while the same prefix with NO following
	// mark is a complete "e" and must stay. So walk the FULL input from
	// the cut: if the rune after the cut extends the last kept cluster
	// (combining mark, Hangul vowel/trailing jamo, skin-tone modifier, or
	// the second half of a flag pair), drop that whole last cluster.
	// Interior invalid bytes (RuneError,1 in the full input) extend
	// nothing and keep the prefix as-is.
	if len(cut) == 0 {
		return ""
	}
	if len(cut) < len(b) {
		next, _ := utf8.DecodeRune(b[len(cut):])
		if next != utf8.RuneError && extendsGrapheme(b[:len(cut)], next) {
			cut = dropLastGrapheme(cut)
		}
	}
	return string(cut)
}

// extendsGrapheme reports whether next, the first rune after a cut, would
// continue the cluster ending at prefix: a combining mark / Hangul jamo
// vowel or trailing consonant / emoji skin-tone modifier always extends
// its base; a regional indicator extends only an odd trailing run of
// them (the second flag half).
func extendsGrapheme(prefix []byte, next rune) bool {
	if isGraphemeTailRune(next) {
		return true
	}
	if next < 0x1f1e6 || next > 0x1f1ff {
		return false
	}
	n := 0
	for len(prefix) > 0 {
		r, size := utf8.DecodeLastRune(prefix)
		if r < 0x1f1e6 || r > 0x1f1ff {
			break
		}
		n++
		prefix = prefix[:len(prefix)-size]
	}
	return n%2 == 1
}

// dropLastGrapheme removes the final cluster from b: the last base rune
// plus any grapheme-tail runes that extend it (and, for a flag, the pair
// mate — dropLastGrapheme only reaches a regional run when extendsGrapheme
// saw an odd count, i.e. a lone half, which is itself the cluster).
func dropLastGrapheme(b []byte) []byte {
	for len(b) > 0 {
		r, size := utf8.DecodeLastRune(b)
		if r == utf8.RuneError && size == 1 {
			break
		}
		b = b[:len(b)-size]
		if !isGraphemeTailRune(r) {
			break
		}
	}
	return b
}

// LastLine returns the last non-blank line of s, with trailing CR (CRLF
// output) and ANSI escapes removed, for parsing a provider CLI final JSON
// line. Snippet is wrong here: CR/ESC become U+FFFD glued to the JSON.
func LastLine(s string) string {
	// Scan backwards for the last non-blank line and strip ANSI only
	// there: splitting and stripping every line walked the whole
	// (up to 1 MiB) launch output for a value only the tail decides.
	// "Blank" stays TrimSpace-after-strip, as the forward scan
	// decided: an ANSI-only line strips to empty and does not win.
	// Strip one leading BOM (encoding signature): a CLI writing its
	// JSON line with a UTF-8 BOM would fail json.Unmarshal on \ufeff{...}.
	s = strings.TrimPrefix(s, "\ufeff")
	for rest := s; rest != ""; {
		i := strings.LastIndexByte(rest, '\n')
		line := rest[i+1:]
		if i < 0 {
			rest = ""
		} else {
			rest = rest[:i]
		}
		line = stripANSI(strings.TrimSuffix(line, "\r"))
		line = strings.TrimPrefix(line, "\ufeff") // BOM on the winning line only
		// Blank = no visible rune: TrimSpace alone classified a
		// format-only tail (U+200B, U+034F) as content, so a provider
		// whose final line is invisible text shadowed its JSON line.
		if strings.TrimFunc(line, isBlankRune) != "" {
			return line
		}
	}
	return ""
}

func stripANSI(s string) string {
	if !strings.ContainsRune(s, 0x1b) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			i++
			continue
		}
		if i+1 >= len(s) {
			break
		}
		switch s[i+1] {
		case '[':
			j := i + 2
			for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
				j++
			}
			i = j + 1
		case ']':
			j := i + 2
			for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
				j++
			}
			if j < len(s) && s[j] == 0x1b {
				j += 2
			} else if j < len(s) {
				j++
			}
			i = j
		default:
			// Skip a whole rune, not a byte: ESC before a multi-byte
			// rune must not orphan its continuation bytes (invalid
			// UTF-8 out of valid input).
			_, size := utf8.DecodeRuneInString(s[i+1:])
			i += 1 + size
		}
	}
	return b.String()
}

// drainCapBytes bounds how much of an HTTP error body is read-and-discarded
// after the snippet is taken, so the keep-alive connection can be reused
// instead of closed. Bodies larger than this are closed unread (the
// transport closes the connection; correct, just not reusable).
const drainCapBytes = 1 << 20

// ReadSnippet reads up to max bytes from r for display, then drains up
// to drainCapBytes more so r's connection can be reused. Returns the
// display bytes (untrimmed; callers truncate/trim as before) and the
// first read/drain error, if any: a truncated body is why a status
// error often carries no hint, so it joins the status rather than
// vanishing. A drain error alone (the snippet already landed)
// joins too — the body was incomplete even though its head was not.
func ReadSnippet(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max))
	_, derr := io.Copy(io.Discard, io.LimitReader(r, drainCapBytes))
	if err != nil {
		return b, err
	}
	return b, derr
}

// DrainBody reads r to EOF (bounded by drainCapBytes) so its connection
// returns to the pool instead of being closed unread by a bare Close.
// Callers that decode a capped prefix (a JSON LimitReader) or bail early
// (an oversized poll, a conflict) leave the tail unread, and Close alone
// discards that connection: the next retry pays a fresh TCP+TLS handshake.
// Past the cap the connection closes unread — correct, just not reusable.
func DrainBody(r io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r, drainCapBytes))
}

// StatusSnippetMaxBytes bounds an HTTP status error's display body:
// StatusSnippet takes these bytes and truncates to the same count (a
// no-op guard against a bound change), so every status error carries
// at most this much body text.
const StatusSnippetMaxBytes = 512

// StatusSnippet reads r's display snippet for an HTTP status error:
// the StatusSnippetMaxBytes head, home-redacted, plus the read error
// to join next to the status. One definition for every status-error
// type (github.statusError, ntfy.pollStatusError, backend's grok RPC),
// whose 512 literals previously had to move together by hand.
func StatusSnippet(r io.Reader) (string, error) {
	msg, err := ReadSnippet(r, StatusSnippetMaxBytes)
	return RedactHome(TruncateBytes(msg, StatusSnippetMaxBytes)), err
}

// ErrOverflow reports that a BoundedWriter reached its cap.
var ErrOverflow = errors.New("output exceeds size limit")

// ErrFileTooLarge reports that ReadCappedFile found more than its limit.
// The bytes read (limit+1) are still returned alongside it, so a caller
// probing only a header can treat the sentinel as "longer than the probe".
var ErrFileTooLarge = errors.New("file exceeds read cap")

// ReadCappedFile reads at most limit+1 bytes of path, so a file larger
// than limit reports ErrFileTooLarge (with the limit+1 bytes) instead of
// buffering whole. The fd closes on every path.
func ReadCappedFile(path string, limit int) ([]byte, error) {
	if limit < 0 {
		return nil, fmt.Errorf("ReadCappedFile: negative limit %d", limit)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return b, ErrFileTooLarge
	}
	return b, nil
}

// OnceWriter forwards writes to w and remembers the first write
// error. Callers whose output must reach the operator (a streamed
// remote run) check Err after the run: an ssh copy may surface the
// failure as a short write on its own path, or a writer that swallows
// errors would otherwise read as a clean run with silently truncated
// output. Safe for concurrent use: ssh copies stdout and stderr from
// separate goroutines.
type OnceWriter struct {
	mu  sync.Mutex
	w   io.Writer
	err error
}

// NewOnceWriter wraps w, recording the first error it returns.
func NewOnceWriter(w io.Writer) *OnceWriter { return &OnceWriter{w: w} }

// Err returns the first error a write hit, or nil.
func (w *OnceWriter) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

func (w *OnceWriter) Write(p []byte) (int, error) {
	// The inner write is under the lock too: the wrapped writer (a terminal, a bytes.Buffer) need not
	// be safe for concurrent use.
	w.mu.Lock()
	n, err := w.w.Write(p)
	if w.err == nil {
		switch {
		case err != nil:
			w.err = err
		case n < len(p):
			w.err = io.ErrShortWrite
		}
	}
	w.mu.Unlock()
	return n, err
}

// ErrorSnippetBytes caps a stderr display snippet.
const ErrorSnippetBytes = 64 << 10

// Writer adapts an io.Writer with a hard byte cap shared across calls.
// Write and Err are safe for concurrent use: exec.Cmd only serializes a
// single Writer shared by Stdout and Stderr, while x/crypto/ssh copies
// stdout and stderr from separate goroutines onto the same writer —
// without the mutex the cap check, the inner (usually bytes.Buffer)
// write, and the error state race and corrupt the capture.
type Writer struct {
	mu  sync.Mutex
	w   io.Writer
	rem int64
	err error
}

// Err returns the first error Write hit (ErrOverflow or the inner
// writer's), or nil. Callers whose success depends on the captured bytes
// must check it: os/exec may report a pipe-close exit instead of the
// copy error, which would silently pass truncated output off as success.
func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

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
	w.mu.Lock()
	defer w.mu.Unlock()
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
		return n, w.err
	}
	return n, nil
}

// stripControls drops C0/C1 controls except tab, and bidi/format runes that
// can spoof displayed text. Interior invalid UTF-8 bytes become U+FFFD (one
// per byte, matching Snippet's remapping path and DisplayPath): kept raw,
// they reached the terminal verbatim and could also combine across a
// dropped rune into a valid control/format rune (e.g. C2, a dropped \x18,
// then 85 forming U+0085) — replacing them on sight removes that synthesis
// hazard too.
func stripControls(b []byte) []byte {
	has := false
	for _, c := range b {
		if (c < 0x20 && c != '\t') || c == 0x7f || c >= 0x80 {
			has = true
			break
		}
	}
	if !has {
		return b
	}
	out := make([]byte, 0, len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			out = utf8.AppendRune(out, utf8.RuneError)
			b = b[1:]
			continue
		}
		if dropRune(r) {
			b = b[size:]
			continue
		}
		out = append(out, b[:size]...)
		b = b[size:]
	}
	return out
}

func dropRune(r rune) bool {
	return (r < 0x20 && r != '\t') || (r >= 0x7f && r <= 0x9f) || isFormat(r)
}
