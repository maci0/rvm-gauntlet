package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A driver name containing "=" (filter.a=b.clean, selected by attributes
// as filter=a=b) cannot ride a -c override key: git splits the -c
// argument at its first "=", so "-c filter.a=b.clean=cat" sets filter.a
// and leaves the a=b driver's command live. driverOverrides must pin it
// through the GIT_CONFIG env tier instead, like scripts/sortie-git-safe.sh.
func TestGitCtxIgnoresEqNamedFilterDriver(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("* filter=a=b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("aaaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "init")
	git("config", "filter.a=b.clean", script)
	git("config", "filter.a=b.smudge", script)

	overrides, envPins, _ := driverOverrides(context.Background(), []string{"-C", dir, "status"})
	if strings.Contains(strings.Join(overrides, " "), "filter.a=b") {
		t.Fatalf("-c overrides carry the =-named driver (git would split at the first =): %v", overrides)
	}
	joinedEnv := strings.Join(envPins, " ")
	if !strings.Contains(joinedEnv, "GIT_CONFIG_KEY_0=filter.a=b.clean") || !strings.Contains(joinedEnv, "GIT_CONFIG_VALUE_0=cat") {
		t.Fatalf("env pins = %v, want filter.a=b.clean pinned to cat", envPins)
	}

	// Same-size content with an old mtime: racily clean, so status must
	// hash the file (running the clean filter) to decide.
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("bbbb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(filepath.Join(dir, "f.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := GitCtx(context.Background(), "-C", dir, "status", "--porcelain"); err != nil {
		t.Fatalf("GitCtx status: %v", err)
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Fatal("=-named filter driver executed during GitCtx status")
	}
}
