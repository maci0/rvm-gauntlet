package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/textbound"
)

// FuzzParseRunFlags fuzzes parseRunFlags, run's hand-rolled parser. Accepted input is recorded in
// the session file, handed to parseHost, or forwarded verbatim to the profile after PROFILE, so
// every token before PROFILE is consumed or rejected (never forwarded), tokens after it pass
// through untouched and in order, valued flags take exactly the next token (or =value), boolean
// flags take none, and a host is valid only with the ssh backend. Backend/host values are
// token-trimmed then lowercased; re-parsing the canonical spelling reproduces the same result.
func FuzzParseRunFlags(f *testing.F) {
	for _, args := range []string{
		"",
		strings.Join([]string{"--backend", "ssh", "--host=me@box", "gauntlet", "-j", "2"}, "\x00"),
		"--backend=grok\x00shell",
		strings.Join([]string{"--detach", "--keep", "--push"}, "\x00"),
		strings.Join([]string{"-d", "k0s", "-r", "project", "--keep"}, "\x00"),
		strings.Join([]string{"--", "gauntlet", "--", "--keep", "-r"}, "\x00"),
		strings.Join([]string{"-e", "PATH", "./x.sh", "-e"}, "\x00"),
		"-e=HOME=x\x00nomad",
		"--help",
		"--host",
		"--backend=",
		"--bogus=x",
		strings.Join([]string{"--backend=ssh", "--host=box", "gauntlet", "--backend=evil"}, "\x00"),
		"--backend=SSH\x00--host=\ufeffbox\x00shell",
		"--host=box",
		"--detach=true",
		strings.Join([]string{"--backend", "--", "x"}, "\x00"),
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
		t.Setenv("SORTIE_BACKEND", "")
		orig := append([]string(nil), args...)
		got, err := parseRunFlags(args)
		if !slices.Equal(args, orig) {
			t.Fatalf("parseRunFlags mutated its input: %q -> %q", orig, args)
		}
		if err != nil || got.help {
			return
		}
		// Only what follows PROFILE reaches the profile: the forwarded args are the input's tail, and
		// the token before them names the profile.
		n := len(got.gauntlet)
		if n >= len(args) || !slices.Equal(got.gauntlet, args[len(args)-n:]) {
			t.Fatalf("parseRunFlags(%q) forwarded %q, not the tail after PROFILE", orig, got.gauntlet)
		}
		profile := args[len(args)-n-1]
		switch {
		case got.profileFile != "":
			if got.profileFile != profile || got.profile != "custom" {
				t.Fatalf("parseRunFlags(%q) profile file %q (profile %q), PROFILE token %q", orig, got.profileFile, got.profile, profile)
			}
		case got.profile == "":
			if profile != "gauntlet" {
				t.Fatalf("parseRunFlags(%q) ran gauntlet for PROFILE token %q", orig, profile)
			}
		case got.profile != profile:
			t.Fatalf("parseRunFlags(%q) profile %q, PROFILE token %q", orig, got.profile, profile)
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
		// Canonical re-spelling re-parses to the same fields.
		var canon []string
		if got.backend != defaultBackend {
			canon = append(canon, "--backend="+got.backend)
		}
		if got.host != "" {
			canon = append(canon, "--host="+got.host)
		}
		if got.message != "" {
			canon = append(canon, "--message="+got.message)
		}
		if got.detach {
			canon = append(canon, "-d")
		}
		if got.envFile != "" {
			canon = append(canon, "--env-file="+got.envFile)
		}
		for _, k := range got.env {
			canon = append(canon, "-e", k)
		}
		if got.image != "" {
			canon = append(canon, "--image="+got.image)
		}
		if got.keep {
			canon = append(canon, "--keep")
		}
		canon = append(canon, "--", profile)
		canon = append(canon, got.gauntlet...)
		again, err := parseRunFlags(canon)
		if err != nil {
			t.Fatalf("parseRunFlags(%q) = %+v, canonical %q re-parse: %v", orig, got, canon, err)
		}
		if again.backend != got.backend || again.host != got.host || again.message != got.message ||
			again.detach != got.detach || again.keep != got.keep || again.profile != got.profile || again.profileFile != got.profileFile ||
			again.envFile != got.envFile || !slices.Equal(again.env, got.env) || again.image != got.image ||
			!slices.Equal(again.gauntlet, got.gauntlet) {
			t.Fatalf("parseRunFlags(%q) = %+v, canonical %q re-parses as %+v", orig, got, canon, again)
		}
	})
}
