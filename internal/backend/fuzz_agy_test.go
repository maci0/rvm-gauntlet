package backend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// FuzzTrustAgyWorkspace fuzzes trustAgyWorkspace, the read-modify-rewrite of
// agy's ~/.gemini/antigravity-cli/settings.json. The file is user/tool
// config crossing a persistence boundary: unrelated values must survive
// byte-exact (RawMessage splice), a non-list trustedWorkspaces must be
// refused (never silently dropped), invalid UTF-8 refused, and a dir
// already trusted (under Clean+NFC) must never be appended twice. A panic
// on crafted settings wedges every agy launch.
func FuzzTrustAgyWorkspace(f *testing.F) {
	for _, s := range []string{
		`{}`,
		`{"trustedWorkspaces":["/existing"],"other":"keep","big":9007199254740993}`,
		`{"trustedWorkspaces":null}`,
		`{"trustedWorkspaces":"/notalist"}`,
		`{"trustedWorkspaces":[1,true,null,"/x"]}`,
		`{"trustedWorkspaces":["/r/café"]}`,
		`null`,
		`[]`,
		`{bad`,
		``,
		`{"other":1} trailing`,
		"{\"other\":\"\xff\"}",
		`{"trustedWorkspaces":["/existing",]}`,
	} {
		f.Add([]byte(s), "/new repo")
	}
	f.Add([]byte(`{"trustedWorkspaces":["/existing"]}`), "/existing/")
	f.Add([]byte(`{"trustedWorkspaces":["/r/café"]}`), "/r/café")
	f.Fuzz(func(t *testing.T, settings []byte, dir string) {
		if len(settings) > 4096 || len(dir) > 512 {
			return
		}
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", string(settings))
		before := settings
		err := trustAgyWorkspace(dir)
		after, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatalf("settings vanished after trustAgyWorkspace(%q): %v", dir, rerr)
		}
		if err != nil {
			// Refusal must be all-or-nothing: the file is rewritten only
			// via temp+rename after every check passes.
			if !bytes.Equal(after, before) {
				t.Fatalf("trustAgyWorkspace(%q) refused (%v) but rewrote settings:\nbefore %q\nafter  %q", dir, err, before, after)
			}
			return
		}
		if !utf8.ValidString(dir) {
			t.Fatalf("trustAgyWorkspace accepted invalid-UTF-8 dir %q", dir)
		}
		if !utf8.Valid(after) {
			t.Fatalf("trustAgyWorkspace(%q) produced invalid UTF-8:\n%s", dir, after)
		}
		var got map[string]json.RawMessage
		dec := json.NewDecoder(bytes.NewReader(after))
		dec.UseNumber()
		if derr := dec.Decode(&got); derr != nil {
			t.Fatalf("trustAgyWorkspace(%q) produced undecodable settings (%v):\n%s", dir, derr, after)
		}
		// Unrelated keys keep their exact raw bytes (UseNumber fidelity):
		// only trustedWorkspaces may change.
		var orig map[string]json.RawMessage
		_ = json.Unmarshal(before, &orig)
		for k, v := range orig {
			if k == "trustedWorkspaces" {
				continue
			}
			compact := func(b []byte) []byte {
				var buf bytes.Buffer
				if err := json.Compact(&buf, b); err != nil {
					return b
				}
				return buf.Bytes()
			}
			if nv, ok := got[k]; !ok || !bytes.Equal(compact(nv), compact(v)) {
				t.Fatalf("trustAgyWorkspace(%q) changed unrelated key %q:\nbefore %s\nafter  %s\nfile:\n%s", dir, k, v, nv, after)
			}
		}
		// The trusted list: valid JSON, contains Clean+NFC(dir) exactly
		// once (counting Clean+NFC-equal entries), existing string
		// entries preserved.
		raw, ok := got["trustedWorkspaces"]
		if !ok {
			t.Fatalf("trustAgyWorkspace(%q) dropped trustedWorkspaces:\n%s", dir, after)
		}
		var list []json.RawMessage
		if uerr := json.Unmarshal(raw, &list); uerr != nil {
			t.Fatalf("trustAgyWorkspace(%q) produced non-list trustedWorkspaces (%v):\n%s", dir, uerr, after)
		}
		cleanDir := norm.NFC.String(filepath.Clean(dir))
		count := 0
		for _, e := range list {
			if len(e) == 0 || e[0] != '"' {
				continue
			}
			var s string
			if json.Unmarshal(e, &s) != nil {
				continue
			}
			if norm.NFC.String(filepath.Clean(s)) == cleanDir {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("trustAgyWorkspace(%q): cleanDir %q appears %d times, want 1:\n%s", dir, cleanDir, count, after)
		}
		// Rerun is a no-op (byte-identical): dedup holds across the
		// persistence boundary, not just in the first rewrite.
		if err := trustAgyWorkspace(dir); err != nil {
			t.Fatalf("rerun trustAgyWorkspace(%q): %v", dir, err)
		}
		again, _ := os.ReadFile(path)
		if !bytes.Equal(again, after) {
			t.Fatalf("rerun trustAgyWorkspace(%q) changed settings:\nfirst  %s\nsecond %s", dir, after, again)
		}
	})
}

// isSubsequenceSpan reports whether out is in with one contiguous span removed.
func isSubsequenceSpan(out, in []byte) bool {
	for i := 0; i <= len(in); i++ {
		for j := i; j <= len(in); j++ {
			if len(in)-(j-i) != len(out) {
				continue
			}
			joined := append(append([]byte{}, in[:i]...), in[j:]...)
			if bytes.Equal(joined, out) {
				return true
			}
		}
	}
	return false
}

// sectionCompleteNow mirrors dropTornTrustSection's completeness rule for
// the first section naming cleanDir.
func sectionCompleteNow(in []byte, cleanDir string) bool {
	lines := strings.Split(string(in), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		const prefix = "[folders.\""
		if !strings.HasPrefix(trimmed, prefix) || !strings.HasSuffix(trimmed, "\"]") {
			continue
		}
		quoted := trimmed[len("[folders.") : len(trimmed)-1]
		p, err := tomlUnquote(quoted)
		if err != nil || norm.NFC.String(filepath.Clean(p)) != cleanDir {
			continue
		}
		haveT, haveD := false, false
		for _, l := range lines[i+1:] {
			s := strings.TrimSpace(l)
			if strings.HasPrefix(s, "[") {
				break
			}
			if s == "trusted = true" {
				haveT = true
			}
			if strings.HasPrefix(s, "decided_at = ") {
				if _, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(s, "decided_at = ")), 10, 64); err == nil {
					haveD = true
				}
			}
		}
		return haveT && haveD
	}
	return false
}

// FuzzDropTornTrustSection fuzzes dropTornTrustSection, the torn-append
// repair for ~/.grok/trusted_folders.toml. Invariants: never panics;
// result is input minus the incomplete section's span (plus its blank
// separator), everything else verbatim; a complete entry is never
// dropped; repeated repair converges.
func FuzzDropTornTrustSection(f *testing.F) {
	complete := "[folders.\"/other\"]\ntrusted = true\ndecided_at = 1\n" +
		"\n[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = 42\n"
	for _, s := range []string{
		"",
		complete,
		"[folders.\"/other\"]\ntrusted = true\ndecided_at = 1\n\n[folders.\"/some/repo\"]\ntrusted = tr",
		"\n[folders.\"/some/repo\"]\n",
		"\n[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = ",
		"\n[folders.\"/some/repo\"]\ntrusted = true\n",
		"\n[folders.\"/some/repo\"]\ndecided_at = 7\ntrusted = true\n",
		"[folders.\"/some/repo\"]",
		"[folders.\"/some/repo\"]\ntrusted = true\ndecided_at = abc\n",
		"[folders.\"/some/repo\"]\ntrusted=false\n",
		"\n\n[folders.\"/some/repo\"]\ntrusted = tr\n[folders.\"/other\"]\ntrusted = true\ndecided_at = 1\n",
		"garbage\n[folders.\"unterminated\ntrusted = true\n",
		"[folders.\"/some/repo\"] \ntrusted = true\ndecided_at = 1\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		if len(in) > 4096 {
			return
		}
		const dir = "/some/repo"
		cleanDir := norm.NFC.String(filepath.Clean(dir))
		out, torn := dropTornTrustSection(in, cleanDir)
		if !torn {
			if !bytes.Equal(out, in) {
				t.Fatalf("dropTornTrustSection(%q) = %q with torn=false, want identity", in, out)
			}
			return
		}
		// Result is input with one contiguous span removed: the
		// incomplete section for cleanDir (plus its blank separator).
		// Everything before and after survives verbatim, in order.
		// Also allow the one blank separator line before the section:
		// out may be in minus the section span minus that line too.
		spanOK := isSubsequenceSpan(out, in)
		if !spanOK {
			// brute: out == in minus section span minus one blank line
			for i := 0; i < len(in) && !spanOK; i++ {
				if in[i] != '\n' {
					continue
				}
				mid := append(append([]byte{}, in[:i]...), in[i+1:]...)
				if isSubsequenceSpan(out, mid) {
					spanOK = true
				}
			}
		}
		if !spanOK {
			t.Fatalf("dropTornTrustSection(%q) = %q, not input minus a span", in, out)
		}
		// No complete entry for cleanDir may be dropped: completeness is
		// dropTornTrustSection's own (trusted = true + decided_at int
		// before the next header), not trustedFolderPresent's header
		// scan (a torn header alone already reads present there).
		if sectionCompleteNow(in, cleanDir) {
			t.Fatalf("dropTornTrustSection dropped a complete entry: in %q out %q", in, out)
		}
		// The incomplete section is gone; a second repair is a no-op
		// unless another incomplete section for the dir remains behind
		// it, in which case each pass strictly shrinks the file.
		out2, torn2 := dropTornTrustSection(out, cleanDir)
		if torn2 && len(out2) >= len(out) {
			t.Fatalf("dropTornTrustSection not converging on %q: -> %q -> %q", in, out, out2)
		}
		if !torn2 && !bytes.Equal(out2, out) {
			t.Fatalf("dropTornTrustSection(%q) changed file with torn=false", out)
		}
		// Sections for other folders survive verbatim.
		for _, line := range strings.Split(string(in), "\n") {
			isQuery := false
			if strings.HasPrefix(strings.TrimSpace(line), "[folders.\"") && strings.HasSuffix(strings.TrimSpace(line), "\"]") {
				q := strings.TrimSpace(line)[len("[folders.") : len(strings.TrimSpace(line))-1]
				if pp, err := tomlUnquote(q); err == nil && norm.NFC.String(filepath.Clean(pp)) == cleanDir {
					isQuery = true
				}
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "[folders.\"") && strings.HasSuffix(trimmed, "\"]") && !isQuery {
				if !strings.Contains(string(out), line) {
					t.Fatalf("dropTornTrustSection(%q) lost other-folder header %q: out %q", in, line, out)
				}
			}
		}
	})
}
