package textbound

import (
	"os"
	"strings"
)

// SanitizedGitEnv strips GIT_CONFIG_COUNT/KEY/VALUE/PARAMETERS env config a
// caller could plant to define git config the repo listing never sees: env
// config overrides repo config, so an env-only driver would escape driver
// enumeration (gitrepo) and a planted env could redefine
// remote.origin.url (session's config read). GIT_CONFIG_GLOBAL/SYSTEM (which
// file git reads) and GIT_CONFIG_NOSYSTEM stay: they are operator
// configuration — e.g. a global url.insteadOf the remote lookup
// legitimately applies — not per-call command definitions. The
// repo-selection vars (GIT_DIR and peers) stay too: a caller that set them
// asked git to operate there, and the listing reads that same repo.
// Fast path: nothing to strip (the common case) — hand back the environ
// copy without a second filtered allocation. Callers set c.Env only;
// nothing mutates the slice in place.
func SanitizedGitEnv() []string {
	env := os.Environ()
	strip := false
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if asciiFoldEq(k, "GIT_CONFIG_COUNT") || asciiFoldEq(k, "GIT_CONFIG_PARAMETERS") ||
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
		// ASCII-only fold: env names are protocol tokens, and strings.ToUpper
		// folds İ/ß into sequences git's own name matching never produces.
		switch {
		case asciiFoldEq(k, "GIT_CONFIG_COUNT"), asciiFoldEq(k, "GIT_CONFIG_PARAMETERS"):
			continue
		case asciiFoldHasPrefix(k, "GIT_CONFIG_KEY_"), asciiFoldHasPrefix(k, "GIT_CONFIG_VALUE_"):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// asciiFoldEq reports ASCII-only case-insensitive equality against an
// uppercase want, without allocating an uppercased copy: env names are
// protocol tokens, so strings.EqualFold's Unicode folding (ß≈ss, İ≈i̇)
// must not invent a match git's own ASCII folding would not make.
func asciiFoldEq(s, want string) bool {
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
	return asciiFoldEq(s[:len(want)], want)
}
