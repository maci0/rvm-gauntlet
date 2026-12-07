package backend

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// FuzzTomlTrustKey fuzzes tomlQuote/tomlUnquote/trustedFolderPresent, the
// hand-rolled parser for grok's ~/.grok/trusted_folders.toml. The file is
// on-disk user/tool config crossing a persistence boundary: trustGrokFolderAt
// appends a section for the query dir only when trustedFolderPresent says
// it is absent, so a false positive trusts the wrong folder (or misses the
// trust and appends duplicates forever) and a panic on a crafted file wedges
// every launch. Any dir must round-trip through tomlQuote->tomlUnquote
// exactly, a file containing the quoted section for a clean dir must report
// present for that dir (and only dirs whose Clean+NFC equals it), and
// arbitrary file bytes must never panic or forge a match for a dir that
// the file does not name under Clean+NFC.
func FuzzTomlTrustKey(f *testing.F) {
	for _, s := range []string{
		"/some/repo",
		"/r/a\"b",
		"/r/a\\b",
		"/r/a\tb",
		"/r/a\nb",
		"/r/a\rb",
		"/r/a\bb",
		"/r/a\fb",
		"/r/a\x01b",
		"/r/a\x0bb",
		"/r/a\x7fb",
		"/r/cafe\u0301",
		"/r/\u202e",
		"/r/\\u0041",
		"/r/\\U00000041",
		"/r/\\\\u0041",
		"/r/\xc3\x28",
		"",
		"/",
		"relative",
		"/r/a b",
		"/r/\xef\xbb\xbfbom",
	} {
		f.Add([]byte(s))
		f.Add([]byte("[folders." + tomlQuote(s) + "]\ntrusted = true\n"))
	}
	f.Add([]byte("[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = 1\n"))
	f.Add([]byte("[folders.\"/r/cafe\\u0301\"]\n"))
	f.Add([]byte("[folders.\"/r/a\\u0001b\"]\n"))
	f.Add([]byte("[folders.\"/r/a\\x01b\"]\n"))
	f.Add([]byte("[folders.\"/r/a\\U00000001b\"]\n"))
	f.Add([]byte("[folders.\"/r/a\\uD800b\"]\n"))
	f.Add([]byte("[folders.\"/r/a\\u\"]\n"))
	f.Add([]byte("[folders.\"unterminated]\n"))
	f.Add([]byte("garbage\x00\xff[folders.\"/x\"]\n"))
	f.Add([]byte("[folders.\"/a\\tb\"]\n[folders.\"/a\\nb\"]\n"))
	f.Fuzz(func(t *testing.T, file []byte) {
		if len(file) > 4096 {
			return
		}
		// Round-trip: every valid-UTF-8 dir survives quote->unquote.
		// (Invalid UTF-8 is rejected by the caller before quoting; here
		// tomlQuote ranges over RuneError, so only assert on valid input.)
		if utf8.Valid(file) {
			s := string(file)
			if got, err := tomlUnquote(tomlQuote(s)); err != nil || got != s {
				t.Fatalf("tomlQuote/tomlUnquote(%q) = %q, %v; want identity", s, got, err)
			}
			// tomlQuote output must never contain a raw control that a
			// TOML parser would reject or that breaks the section line:
			// no byte below 0x20 except the escapes' visible chars, and
			// the full quoted form is one line.
			q := tomlQuote(s)
			if strings.ContainsAny(q, "\n\r") {
				t.Fatalf("tomlQuote(%q) = %q spans lines", s, q)
			}
			for _, r := range q {
				if r < 0x20 || r == 0x7f {
					t.Fatalf("tomlQuote(%q) = %q kept raw control %U", s, q, r)
				}
			}
		}
		// Presence oracle over arbitrary file bytes: for the queried dir
		// the file itself contains the quoted section header, checked
		// independently of trustedFolderPresent's Clean/NFC folding by
		// using only already-clean, already-NFC query dirs derived from
		// valid file content. Simpler sound invariant: a present result
		// must be justified by a [folders."..."] line in the file whose
		// decoded+cleaned+NFC value equals the query; and a file that
		// literally contains [folders.<quote>] for the query must read
		// present. Probe with a few candidate queries.
		candidates := []string{"/some/repo", "/r/a\tb", "/r/a\x01b", "/r/cafe\u0301", "/x", "/other"}
		for _, dir := range dirCandidates(file, candidates) {
			cleanDir := norm.NFC.String(filepath.Clean(dir))
			if !utf8.ValidString(dir) {
				continue
			}
			present := trustedFolderPresent(file, cleanDir)
			header := "[folders." + tomlQuote(cleanDir) + "]"
			if bytes.Contains(file, []byte(header)) && !present {
				t.Fatalf("trustedFolderPresent(%q, %q) missed literal header %q", file, cleanDir, header)
			}
			if present && !bytes.Contains(file, []byte("[folders.")) {
				t.Fatalf("trustedFolderPresent(%q, %q) = true with no folders header", file, cleanDir)
			}
			if present {
				// Justify: some header line in the file decodes (under
				// Clean+NFC) to cleanDir.
				found := false
				for line := range strings.SplitSeq(string(file), "\n") {
					line = strings.TrimSpace(line)
					const prefix = "[folders.\""
					if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, "\"]") {
						continue
					}
					quoted := line[len("[folders.") : len(line)-1]
					if p, err := tomlUnquote(quoted); err == nil && norm.NFC.String(filepath.Clean(p)) == cleanDir {
						found = true
					}
				}
				// The literal-contains fast path (NFC whole-file scan)
				// can match a header whose raw line carries trailing
				// junk in a way the per-line oracle rejects; only fail
				// when neither the literal header nor a line justifies it.
				if !found && !bytes.Contains(file, []byte(header)) {
					t.Fatalf("trustedFolderPresent(%q, %q) = true unjustified", file, cleanDir)
				}
			}
			// A dir the file never names (no header at all) must not match.
			if !bytes.Contains(file, []byte("[folders.")) && present {
				t.Fatalf("trustedFolderPresent(%q, %q) = true on headerless file", file, cleanDir)
			}
		}
	})
}

// dirCandidates returns the fixed probe dirs plus any dir a header line in
// file names, so presence is checked against exactly what the file claims.
func dirCandidates(file []byte, fixed []string) []string {
	out := append([]string{}, fixed...)
	for line := range strings.SplitSeq(string(file), "\n") {
		line = strings.TrimSpace(line)
		const prefix = "[folders.\""
		if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, "\"]") {
			continue
		}
		quoted := line[len("[folders.") : len(line)-1]
		if p, err := tomlUnquote(quoted); err == nil {
			out = append(out, p)
		}
	}
	return out
}
