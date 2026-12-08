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
	gotAbs, err := agyLog(s)
	if err != nil {
		t.Fatalf("padded-absolute XDG: agyLog err = %v", err)
	}
	if want := filepath.Join(abs, "rvm-gauntlet", "agy", s.ID+".log"); gotAbs != want {
		t.Errorf("padded-absolute XDG: agyLog = %q, want %q", gotAbs, want)
	}

	t.Setenv("XDG_CACHE_HOME", "   ")
	got, err := agyLog(s)
	if err != nil {
		t.Fatalf("blank XDG: agyLog err = %v", err)
	}
	// Blank counts as unset: platform cache dir (cli.cacheDir rule),
	// never a hardcoded ~/.cache split from every other cache file.
	if want, err := userCacheDir(); err != nil {
		t.Fatalf("userCacheDir() = %v", err)
	} else if want2 := filepath.Join(want, "rvm-gauntlet", "agy", s.ID+".log"); got != want2 {
		t.Errorf("blank XDG: agyLog = %q, want %q (platform cache dir)", got, want2)
	}

	// Relative XDG_CACHE_HOME refuses (like cli.cacheDir) instead of
	// falling back to the temp dir, which split the log from the cache.
	t.Setenv("XDG_CACHE_HOME", "relative/cache")
	if got, err := agyLog(s); err == nil || !strings.Contains(err.Error(), "relative") {
		t.Errorf("relative XDG: agyLog = %q, %v, want relative refusal", got, err)
	}
	if v, ok := os.LookupEnv("XDG_CACHE_HOME"); !ok || v == "" {
		t.Fatal("test setup lost XDG_CACHE_HOME")
	}
	_ = home
}

// agyLogPath is agyLog for tests that must plant/read the log file: a
// resolution error here is a test-environment failure, not behavior.
func agyLogPath(s *session.Session) string {
	p, err := agyLog(s)
	if err != nil {
		panic(err)
	}
	return p
}
