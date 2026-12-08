package gitrepo

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGitCtxStripsCRLFTrailingLineEnding(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub git is a POSIX shell script")
	}
	dir := t.TempDir()
	stub := "#!/bin/sh\nprintf '/tmp/repo\\r\\n'\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	got, err := GitCtx(context.Background(), "rev-parse", "--show-toplevel")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/tmp/repo" || strings.Contains(got, "\r") {
		t.Errorf("GitCtx CRLF = %q, want %q without CR", got, "/tmp/repo")
	}
}
