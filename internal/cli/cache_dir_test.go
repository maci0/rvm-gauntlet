package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// cacheDir mirrors the XDG rule DefaultStore documents but on the cache
// axis: a relative or padded-blank XDG_CACHE_HOME must not silently
// become a cwd-relative cache (update would then download into, and
// replace the binary from, whatever directory the user cd'd into).
// The existing happy-path case (absolute XDG set) lives in extra_test.go.
func TestCacheDirXDGEdges(t *testing.T) {
	// Relative XDG_CACHE_HOME is an error, named.
	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	if _, err := cacheDir(); err == nil || !strings.Contains(err.Error(), "relative") {
		t.Errorf("cacheDir(relative XDG) err = %v, want a relative-path refusal", err)
	}
	// Padded relative is trimmed first, still relative.
	t.Setenv("XDG_CACHE_HOME", "  padded/rel\t")
	if _, err := cacheDir(); err == nil {
		t.Error("cacheDir(padded relative XDG) succeeded, want refusal")
	}
	// Padded absolute is trimmed and accepted.
	abs := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", "  "+abs+"  ")
	d, err := cacheDir()
	if err != nil || d != filepath.Join(abs, "rvm-gauntlet") {
		t.Errorf("cacheDir(padded abs) = %q, %v; want %q", d, err, filepath.Join(abs, "rvm-gauntlet"))
	}
	// Blank-but-set counts as unset and falls back to the home-based
	// default, never a cwd-relative ".cache/...".
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "   ")
	d, err = cacheDir()
	if err != nil {
		t.Fatalf("cacheDir(blank XDG) = %v", err)
	}
	switch runtime.GOOS {
	case "darwin":
		if want := filepath.Join(home, "Library", "Caches", "rvm-gauntlet"); d != want {
			t.Errorf("cacheDir(blank) darwin = %q, want %q", d, want)
		}
	case "windows":
		// Falls through to ~/.cache when LocalAppData is blank.
		if want := filepath.Join(home, ".cache", "rvm-gauntlet"); d != want && d != filepath.Join(strings.TrimSpace(getenvForTest("LocalAppData")), "rvm-gauntlet") {
			t.Errorf("cacheDir(blank) windows = %q", d)
		}
	default:
		if want := filepath.Join(home, ".cache", "rvm-gauntlet"); d != want {
			t.Errorf("cacheDir(blank) = %q, want %q", d, want)
		}
	}
	if filepath.IsAbs(d) != true {
		t.Errorf("cacheDir(blank) = %q, want an absolute path", d)
	}
	// Blank XDG with an empty (but set) HOME: textbound.HomeDir rejects the
	// ("", nil) home os.UserHomeDir can return for HOME="", so cacheDir
	// errors rather than joining onto "" and returning a cwd-relative
	// ".cache/rvm-gauntlet". Where the passwd database supplies a home
	// anyway (os/user fallback), the result is that absolute home — what
	// must never happen is a relative path.
	t.Setenv("HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	if runtime.GOOS != "windows" {
		d, err := cacheDir()
		if err == nil && !filepath.IsAbs(d) {
			t.Errorf("cacheDir(blank XDG, empty HOME) = %q, want an error or an absolute fallback, never cwd-relative", d)
		}
	}
	// XDG_CACHE_HOME is a path env: a leading Unicode space stays part of
	// the path (unlike token envs), so NBSP-padded is relative, not trimmed.
	if runtime.GOOS != "windows" {
		t.Setenv("XDG_CACHE_HOME", "\u00a0relative/cache")
		if _, err := cacheDir(); err == nil {
			t.Error("cacheDir(NBSP-padded relative XDG) succeeded, want refusal")
		}
	}
}

func getenvForTest(k string) string {
	return strings.TrimSpace(os.Getenv(k))
}
