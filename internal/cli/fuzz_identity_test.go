package cli

import (
	"strings"
	"testing"
)

// oracleGitIdentity is the independent contract for parseGitIdentity:
// NUL-framed entries, key\nvalue split at the first newline only (a
// value may itself contain newlines and key-shaped lines), last
// matching entry wins, bare/valueless and unknown-key entries skipped.
func oracleGitIdentity(cfg string) (name, email string) {
	for entry := range strings.SplitSeq(cfg, "\x00") {
		key, val, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		switch key {
		case "user.name":
			name = val
		case "user.email":
			email = val
		}
	}
	return name, email
}

// FuzzParseGitIdentity fuzzes parseGitIdentity over the NUL-framed
// `git config --get-regexp -z` output prepare()/doctor consume. The
// config values are local-repo state a clone (or a malicious
// .git/config) controls, and the parsed name/email are sent to the
// machine as its commit identity under remote.Quote paths: a value
// smuggled across the newline/NUL framing (a forged user.email line
// inside user.name) would commit under the wrong identity, and a
// valueless or duplicated key must resolve last-scope-wins like git.
func FuzzParseGitIdentity(f *testing.F) {
	for _, s := range []string{
		"user.name\nJane Doe\x00user.email\nj@example.com\x00",
		"user.name\na\nb-injected\x00user.email\ne@example.com\x00",
		"user.name\nglobal\x00user.name\nlocal\x00user.email\ng@example.com\x00user.email\nl@example.com\x00",
		"user.name\x00user.email\ne@example.com\x00",
		"user.name\n\nlead\x00user.email\ntrail\n\x00",
		"user.name\nfirst\nuser.email\nforged@evil\x00user.email\nreal@example.com\x00",
		"user.name\nx\x00junk\nvalue\x00USER.NAME\nupper\x00",
		"user.email \nspaced\x00user.name\t\ntabbed\x00",
		"",
		"\x00\x00",
		"garbage-without-newline",
		"user.name\nunterminated",
		"user.email\ne@example.com",
		"\n\n\x00user.name\n\x00user.email\n\x00",
		"user.name\ncr\rlf\r\n\x00user.email\ne\x00trailing",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, cfg string) {
		if len(cfg) > 4096 {
			return
		}
		gotName, gotEmail := parseGitIdentity(cfg)
		wantName, wantEmail := oracleGitIdentity(cfg)
		if gotName != wantName || gotEmail != wantEmail {
			t.Fatalf("parseGitIdentity(%q) = (%q, %q), want (%q, %q)", cfg, gotName, gotEmail, wantName, wantEmail)
		}
		// Framing boundary: no NUL can survive into either value (NUL
		// terminates the entry in the oracle the launch relies on),
		// and a value without any user.name/user.email entry header
		// after a NUL boundary stays empty — garbage segments must
		// never leak a forged identity.
		if strings.ContainsRune(gotName, '\x00') || strings.ContainsRune(gotEmail, '\x00') {
			t.Fatalf("parseGitIdentity(%q) leaked NUL into (%q, %q)", cfg, gotName, gotEmail)
		}
		if gotName != "" && !strings.Contains(cfg, "\x00user.name\n") && !strings.HasPrefix(cfg, "user.name\n") {
			// A non-empty name is only legitimate from a real entry
			// header at a framing boundary (start or after NUL).
			if !strings.Contains(cfg, "user.name\n"+gotName) {
				t.Fatalf("parseGitIdentity(%q) forged name %q without a boundary header", cfg, gotName)
			}
		}
	})
}
