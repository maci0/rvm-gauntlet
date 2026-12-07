package backend

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// stubTmux writes an executable `tmux` stub honouring exit codes: absent
// session exits 1, any other failure exits 2 with stderr text.
func stubTmux(t *testing.T, exit int) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n"
	if exit == 1 {
		script += "exit 1\n"
	} else {
		script += "echo 'no server running' >&2\nexit 2\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestAgyStatusAbsentSessionVsMissingTmux(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	a := agy{}
	stubTmux(t, 1)
	if got := a.Status(context.Background(), s); got != Stopped {
		t.Errorf("Status with no tmux session = %q, want stopped", got)
	}
	stubTmux(t, 2)
	if got := a.Status(context.Background(), s); got != Unknown {
		t.Errorf("Status with broken tmux = %q, want unknown (not stopped)", got)
	}
	t.Setenv("PATH", t.TempDir())
	if got := a.Status(context.Background(), s); got != Unknown {
		t.Errorf("Status with no tmux binary = %q, want unknown (not stopped)", got)
	}
}

func TestAgyReleaseReportsBrokenTmux(t *testing.T) {
	s := &session.Session{ID: "1207-150000"}
	a := agy{}
	stubTmux(t, 1)
	if err := a.Release(context.Background(), s); err != nil {
		t.Errorf("Release with no session = %v, want nil", err)
	}
	stubTmux(t, 2)
	if err := a.Release(context.Background(), s); err == nil {
		t.Error("Release with broken tmux succeeded; want the tmux error surfaced")
	}
}

func runStub(t *testing.T, exit string) error {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nexit "+exit+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := exec.Command(filepath.Join(dir, "tmux")).Output()
	return err
}

func TestTmuxAbsentIsNotOtherErrors(t *testing.T) {
	if !tmuxAbsent(runStub(t, "1")) {
		t.Error("tmuxAbsent(exit 1) = false")
	}
	if tmuxAbsent(runStub(t, "2")) {
		t.Error("tmuxAbsent(exit 2) = true")
	}
	if tmuxAbsent(nil) {
		t.Error("tmuxAbsent(nil) = true")
	}
	if tmuxAbsent(errors.New("exit status 1")) {
		t.Error("tmuxAbsent(string error) = true; want typed ExitError only")
	}
}
