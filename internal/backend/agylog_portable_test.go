package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// agyLog must honor a padded-absolute XDG_CACHE_HOME and treat a blank one
// as unset (home cache), like cli.cacheDir; os.UserCacheDir errors on both
// and the old TempDir fallback silently split the agy log from the cache.
func TestAgyLogCacheDirRules(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s := &session.Session{ID: "1207-150000"}

	abs := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", "  "+abs+"  ")
	if got, want := agyLog(s), filepath.Join(abs, "rvm-gauntlet", "agy", s.ID+".log"); got != want {
		t.Errorf("padded-absolute XDG: agyLog = %q, want %q", got, want)
	}

	t.Setenv("XDG_CACHE_HOME", "   ")
	got := agyLog(s)
	// Blank counts as unset: platform cache dir (cli.cacheDir rule),
	// never a hardcoded ~/.cache split from every other cache file.
	if want, err := userCacheDir(); err != nil {
		t.Fatalf("userCacheDir() = %v", err)
	} else if want2 := filepath.Join(want, "rvm-gauntlet", "agy", s.ID+".log"); got != want2 {
		t.Errorf("blank XDG: agyLog = %q, want %q (platform cache dir)", got, want2)
	}

	// Relative XDG errors in os.UserCacheDir; agyLog falls back to TempDir
	// (never cwd-relative, never a padded relative path).
	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	if got := agyLog(s); !filepath.IsAbs(got) || strings.Contains(got, "relative") {
		t.Errorf("relative XDG: agyLog = %q, want absolute fallback without relative segment", got)
	}
	if v, ok := os.LookupEnv("XDG_CACHE_HOME"); !ok || v == "" {
		t.Fatal("test setup lost XDG_CACHE_HOME")
	}
	_ = home
}
