package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// A hostile or broken grok CLI must not inject terminal escapes or forged
// log lines into the error the operator reads: launchAt echoes its output
// in failure messages, now single-lined.
func TestGrokLaunchFailureSingleLine(t *testing.T) {
	// Needs a grok binary: stub one on PATH.
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf 'bad\\033[31mRED\\nFAKE LOG line\\n'\nexit 3\n"
	if err := os.WriteFile(filepath.Join(dir, "grok"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// trustGrokFolderAt writes under HOME; sandbox it.
	t.Setenv("HOME", t.TempDir())
	s := &session.Session{ID: "1207-150000", Dir: t.TempDir()}
	err := (grok{}).launchAt(context.Background(), s, "prompt", time.Now())
	if err == nil {
		t.Fatal("launchAt with failing grok succeeded")
	}
	msg := err.Error()
	if strings.Contains(msg, "\x1b") || strings.Contains(msg, "\n") {
		t.Errorf("launch failure kept controls/newlines: %q", msg)
	}
	if !strings.Contains(msg, "FAKE LOG line") {
		t.Errorf("launch failure lost content: %q", msg)
	}
}
