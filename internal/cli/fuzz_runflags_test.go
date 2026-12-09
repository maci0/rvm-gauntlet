package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// FuzzParseRunFlags fuzzes parseRunFlags, the hand-rolled --rvm-* argument
// parser split from gauntlet's own flags. Everything accepted here is either
// recorded in the session file / handed to parseHost, or forwarded verbatim
// as gauntlet arguments after "--", so the split itself is the boundary:
// tokens before "--" that look like --rvm- flags must be consumed or rejected
// (never silently forwarded), tokens after "--" must pass through untouched
// and in order, valued flags must take exactly the next token (or =value),
// boolean flags must take none, and a host is only valid with the ssh backend.
// Backend/host values are token-trimmed then lower-cased: re-parsing the
// canonical spelling must reproduce the same result.
func FuzzParseRunFlags(f *testing.F) {
	for _, args := range []string{
		"",
		strings.Join([]string{"--rvm-backend", "ssh", "--rvm-host=me@box", "-j", "2"}, "\x00"),
		"--rvm-backend=grok",
		strings.Join([]string{"--rvm-detach", "--rvm-keep", "--push"}, "\x00"),
		strings.Join([]string{"-r", "project", "--rvm-keep"}, "\x00"),
		strings.Join([]string{"--", "--rvm-keep", "-r"}, "\x00"),
		"--rvm-help",
		"--rvm-host",
		"--rvm-backend=",
		"--rvm-bogus=x",
		strings.Join([]string{"--rvm-backend=ssh", "--rvm-host=box", "--", "--rvm-backend=evil"}, "\x00"),
		"--rvm-backend=SSH\x00--rvm-host=\ufeffbox",
		"--rvm-host=box",
		"--rvm-detach=true",
		strings.Join([]string{"--rvm-backend", "--", "x"}, "\x00"),
	} {
		f.Add(args)
	}
	f.Fuzz(func(t *testing.T, joined string) {
		if len(joined) > 4096 {
			return
		}
		var args []string
		if joined != "" {
			args = strings.Split(joined, "\x00")
		}
		if len(args) > 32 {
			return
		}
		for _, a := range args {
			if len(a) > 512 {
				return
			}
		}
		t.Setenv("RVM_BACKEND", "")
		orig := append([]string(nil), args...)
		got, err := parseRunFlags(args)
		if !slices.Equal(args, orig) {
			t.Fatalf("parseRunFlags mutated its input: %q -> %q", orig, args)
		}
		// Everything after a leading "--" is gauntlet's, byte for byte.
		for i, a := range args {
			if a != "--" {
				continue
			}
			if err == nil {
				suffix := args[i+1:]
				if len(got.gauntlet) < len(suffix) ||
					!slices.Equal(got.gauntlet[len(got.gauntlet)-len(suffix):], suffix) {
					t.Fatalf("parseRunFlags(%q) gauntlet = %q, want suffix %q after --", orig, got.gauntlet, suffix)
				}
			}
			break
		}
		if err != nil {
			return
		}
		// No --rvm- token may leak into gauntlet's arguments from before "--".
		// Tokens before the first "--" (or all tokens, when there is none)
		// that were forwarded must not carry the --rvm- prefix: a valued
		// --rvm- flag consumes its value too, so any forwarded pre-"--"
		// token with that prefix is a leak, not a value.
		before := args
		for i, a := range args {
			if a == "--" {
				before = args[:i]
				break
			}
		}
		for _, a := range got.gauntlet {
			for _, o := range before {
				if a == o && strings.HasPrefix(o, "--rvm-") {
					t.Fatalf("parseRunFlags(%q) forwarded %q to gauntlet", orig, a)
				}
			}
		}
		if got.help {
			return
		}
		if got.host != "" && got.backend != "ssh" {
			t.Fatalf("parseRunFlags(%q) accepted host %q with backend %q", orig, got.host, got.backend)
		}
		if got.backend != textbound.TrimEnvToken(got.backend) && got.backend != strings.ToLower(textbound.TrimEnvToken(got.backend)) {
			t.Fatalf("parseRunFlags(%q) backend %q not trimmed/lower-cased", orig, got.backend)
		}
		if got.host != "" && got.host != textbound.TrimEnvToken(got.host) {
			t.Fatalf("parseRunFlags(%q) host %q not token-trimmed", orig, got.host)
		}
		// Canonical re-spelling must re-parse to the same fields.
		var canon []string
		if got.backend != defaultBackend {
			canon = append(canon, "--rvm-backend="+got.backend)
		}
		if got.host != "" {
			canon = append(canon, "--rvm-host="+got.host)
		}
		if got.message != "" {
			canon = append(canon, "--rvm-message="+got.message)
		}
		if got.detach {
			canon = append(canon, "--rvm-detach")
		}
		switch {
		case got.profileFile != "":
			canon = append(canon, "--rvm-profile-file="+got.profileFile)
		case got.profile != "":
			canon = append(canon, "--rvm-profile="+got.profile)
		}
		if got.envFile != "" {
			canon = append(canon, "--rvm-env-file="+got.envFile)
		}
		if got.image != "" {
			canon = append(canon, "--rvm-image="+got.image)
		}
		if got.keep {
			canon = append(canon, "--rvm-keep")
		}
		canon = append(canon, "--")
		canon = append(canon, got.gauntlet...)
		again, err := parseRunFlags(canon)
		if err != nil {
			t.Fatalf("parseRunFlags(%q) = %+v, canonical %q re-parse: %v", orig, got, canon, err)
		}
		if again.backend != got.backend || again.host != got.host || again.message != got.message ||
			again.detach != got.detach || again.keep != got.keep || again.profile != got.profile || again.profileFile != got.profileFile ||
			again.envFile != got.envFile || again.image != got.image ||
			!slices.Equal(again.gauntlet, got.gauntlet) {
			t.Fatalf("parseRunFlags(%q) = %+v, canonical %q re-parses as %+v", orig, got, canon, again)
		}
	})
}
