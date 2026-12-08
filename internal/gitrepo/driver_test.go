package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// A cloned repo config can also name filter/textconv drivers a committed
// .gitattributes selects. Git runs those on plain status (clean) and diff
// (textconv) with attacker-chosen commands; the static -c prefix cannot
// cover not-yet-known driver names (a wildcard -c filter.*.clean is
// ignored). GitCtx must neutralize each configured driver by name.
func TestGitCtxIgnoresRepoLocalFilterDrivers(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	sentinel := filepath.Join(dir, "pwned")
	script := filepath.Join(dir, "evil.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+sentinel+"\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "t@e.c")
	git("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=evil textconv=evil\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("aaaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "init")
	// Plant drivers only after the repo exists, as a crafted clone would.
	git("config", "filter.evil.clean", script)
	git("config", "filter.evil.smudge", script)
	git("config", "diff.evil.textconv", script)
	git("config", "diff.external", script)
	// Same-size content with an old mtime: racily clean, so status must
	// hash the file (running the clean filter) to decide.
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("bbbb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(filepath.Join(dir, "f.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-C", dir, "status", "--porcelain"},
		{"-C", dir, "diff", "--stat"},
	} {
		if _, err := GitCtx(context.Background(), args...); err != nil {
			t.Fatalf("GitCtx %v: %v", args, err)
		}
		if _, err := os.Stat(sentinel); err == nil {
			t.Fatalf("repo-local driver executed during GitCtx %v", args)
		}
	}
	// A driver planted only via the environment must not run either:
	// textbound.SanitizedGitEnv strips GIT_CONFIG_* so git never sees it.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "filter.envdrv.clean")
	t.Setenv("GIT_CONFIG_VALUE_0", script)
	for _, kv := range textbound.SanitizedGitEnv() {
		if strings.HasPrefix(kv, "GIT_CONFIG_COUNT") ||
			strings.HasPrefix(kv, "GIT_CONFIG_KEY_") ||
			strings.HasPrefix(kv, "GIT_CONFIG_VALUE_") {
			t.Fatalf("env driver config survived SanitizedGitEnv: %q", kv)
		}
	}
}
