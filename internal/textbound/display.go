package textbound

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// DisplayPath renders p for messages meant to be shared (doctor output, bug
// reports): a path under $HOME collapses to ~/..., anything else keeps only
// its trailing components, so a username-bearing home directory never leaks.
// The collapsed form joins with the platform separator, never hardcoded "/".
func DisplayPath(p string) string {
	if !utf8.ValidString(p) {
		// Invalid UTF-8 (legal POSIX filenames) would pass SingleLine
		// verbatim into shareable output as terminal garbage: replace
		// invalid bytes with U+FFFD, then collapse home on the cleaned
		// string.
		p = strings.ToValidUTF8(p, "\ufffd")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		// NFC on both sides: macOS reports $HOME in NFD while git/config
		// may carry NFC (or the reverse), and a byte mismatch leaks the
		// username-bearing path. Rel, not a home+"/" prefix: separators
		// differ (Windows), a trailing separator on $HOME defeats a
		// prefix, and a sibling like $HOME2 must not collapse (Rel yields
		// ".." then).
		np, nh := norm.NFC.String(p), norm.NFC.String(home)
		if rel, err := filepath.Rel(nh, np); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel == "." {
				return "~"
			}
			return "~" + string(filepath.Separator) + SingleLine(rel)
		}
	}
	// Paths are operator input (env paths, config dirs) and doctor output
	// lands in bug reports, so home components and embedded controls must
	// not survive.
	clean := filepath.Clean(p)
	// Trailing two components by separator scan (no component slice).
	// With fewer than two separators the whole cleaned path is kept (root
	// "/" included).
	sep := string(filepath.Separator)
	joined := clean
	if idx := strings.LastIndex(clean, sep); idx > 0 {
		if j := strings.LastIndex(clean[:idx], sep); j >= 0 {
			joined = clean[j+1:]
		}
	}
	return SingleLine(joined)
}

// RedactHome replaces a literal $HOME prefix inside free text (a git/tool
// snippet naming a -C path) with ~/…, so a username-bearing home never
// reaches a shareable error through a quoted snippet. Paths outside $HOME
// are left as-is: DisplayPath's trailing-component collapse would lose the
// diagnostic, and a non-home absolute path names no user.
func RedactHome(s string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return s
	}
	// Clean folds a trailing-separator $HOME (padded env) that a literal
	// match would miss.
	nh := filepath.Clean(norm.NFC.String(home))
	ns := norm.NFC.String(s)
	if !strings.Contains(ns, nh) {
		return s
	}
	// Redact the NFC text: a peer tool may report home in NFD (macOS)
	// while $HOME is NFC, and a byte match on either spelling misses the
	// other (as in DisplayPath). redactHomeOnce keeps $HOME2 siblings. NFC
	// is identity on NFC text, so the common case changes only the
	// collapse.
	return redactHomeOnce(ns, nh)
}

// HomeDir returns the user's home directory, treating an empty result as an
// error: os.UserHomeDir returns ("", nil) for an empty-but-set $HOME, and
// filepath.Join("", ...) is then cwd-relative, the cwd dependence the XDG
// rules in session.DefaultStore/cli.cacheDir prevent. Callers building paths
// from the home must not ignore the error.
func HomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil && home == "" {
		err = errors.New("home directory is empty")
	}
	return home, err
}

// SyncDir fsyncs dir so a create/rename/link inside it survives power loss,
// for every durable publish (session store, release cache, CLI logs, backend
// trust files). Callers wrap the error with their own context and surface
// it: a rejected directory sync must not pass as saved. On Windows
// syncDirHandle (syncdir_windows.go) uses FlushFileBuffers.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	serr := syncDirHandle(d)
	cerr := d.Close()
	if serr != nil {
		return serr
	}
	return cerr
}

// MissingDirs lists the chain at or above dir that does not exist yet,
// deepest first. Snapshot it before os.MkdirAll so the caller can fsync
// the parent of every directory the create added: syncing only the
// innermost dir leaves its own entry (and each new ancestor's) one power
// loss from rolling back.
func MissingDirs(dir string) []string {
	var missing []string
	for d := filepath.Clean(dir); ; {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append(missing, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return missing
}

// RedactFSErr strips the path-carrying layer from a filesystem error for
// shareable messages, keeping the errno text; ErrNotExist reads as "no such
// file". Shared by vm, session and cli so the rendering cannot drift.
func RedactFSErr(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("no such file")
	}
	return unwrapPathErr(err)
}

// redactHomeOnce replaces every boundary-delimited occurrence of h in s
// with ~: the match must end the string or precede a path separator, so a
// sibling ($HOME2) sharing h as a byte prefix keeps its name.
func redactHomeOnce(s, h string) string {
	sep := string(filepath.Separator)
	var b strings.Builder
	for {
		i := strings.Index(s, h)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		rest := s[i+len(h):]
		if rest == "" || strings.HasPrefix(rest, sep) {
			b.WriteString(s[:i])
			b.WriteByte('~')
			s = rest
			continue
		}
		// Sibling prefix: keep through the match untouched, search on.
		b.WriteString(s[:i+len(h)])
		s = rest
	}
}

// unwrapPathErr returns the Err of the outermost *PathError in err's chain
// (else *LinkError, else *SyscallError), dropping the raw path but keeping
// the errno text; otherwise err. Deeper wraps keep their types.
func unwrapPathErr(err error) error {
	var pe *os.PathError
	var le *os.LinkError
	var se *os.SyscallError
	switch {
	case errors.As(err, &pe):
		return pe.Err
	case errors.As(err, &le):
		return le.Err
	case errors.As(err, &se):
		return se.Err
	default:
		return err
	}
}
