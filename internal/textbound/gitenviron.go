package textbound

import (
	"os"
	"strings"
)

// SanitizedGitEnv returns os.Environ() without GIT_CONFIG_COUNT/KEY_*/
// VALUE_*/PARAMETERS, env config a caller could plant that overrides repo
// config unseen by the repo listing: an env-only driver would escape driver
// enumeration (gitrepo), and a planted env could redefine remote.origin.url
// (session's config read). Kept: GIT_CONFIG_GLOBAL/SYSTEM/NOSYSTEM (operator
// configuration, e.g. a global url.insteadOf the remote lookup legitimately
// applies) and the repo-selection vars (GIT_DIR and peers: the caller asked
// git to operate there, and the listing reads that repo). With nothing to
// strip it returns the environ copy unfiltered; callers only set c.Env and
// never mutate the slice.
func SanitizedGitEnv() []string {
	env := os.Environ()
	strip := false
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if ASCIIFoldEq(k, "GIT_CONFIG_COUNT") || ASCIIFoldEq(k, "GIT_CONFIG_PARAMETERS") ||
			asciiFoldHasPrefix(k, "GIT_CONFIG_KEY_") || asciiFoldHasPrefix(k, "GIT_CONFIG_VALUE_") {
			strip = true
			break
		}
	}
	if !strip {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		// ASCII-only fold (see ASCIIFoldEq).
		switch {
		case ASCIIFoldEq(k, "GIT_CONFIG_COUNT"), ASCIIFoldEq(k, "GIT_CONFIG_PARAMETERS"):
			continue
		case asciiFoldHasPrefix(k, "GIT_CONFIG_KEY_"), asciiFoldHasPrefix(k, "GIT_CONFIG_VALUE_"):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// ASCIIFoldEq reports ASCII-only case-insensitive equality against an
// uppercase want, without allocating: env names are protocol tokens, so
// Unicode folding (strings.EqualFold, strings.ToUpper: ß≈ss, İ≈i̇) must not
// invent a match git's ASCII folding would not make.
func ASCIIFoldEq(s, want string) bool {
	if len(s) != len(want) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != want[i] {
			return false
		}
	}
	return true
}

func asciiFoldHasPrefix(s, want string) bool {
	if len(s) < len(want) {
		return false
	}
	return ASCIIFoldEq(s[:len(want)], want)
}
