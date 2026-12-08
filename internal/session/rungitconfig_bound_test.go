package session

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestRunGitConfigBoundByWaitDelay pins runGitConfig to execctx: a fake
// git that exits at once but leaves a child holding its stdout pipe must
// not pin Output until that child exits on its own (30s here). execctx's
// WaitDelay bounds the wait instead (~5s); a plain CommandContext waited
// the full 30s and kept the goroutine and pipe fd for the duration.
func TestRunGitConfigBoundByWaitDelay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake git")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nsleep 30 &\necho hi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	start := time.Now()
	_, _ = runGitConfig(dir, "remote.origin.url")
	if elapsed := time.Since(start); elapsed >= 20*time.Second {
		t.Fatalf("runGitConfig waited %s for a pipe-holding grandchild; want the WaitDelay bound", elapsed)
	}
}
