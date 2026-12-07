package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestListOmitsArgs pins the privacy fix: session Args are free-form gauntlet
// flags/values and may carry personal data (paths, prompts, names); ls must
// not print them to stdout. The full args stay only in the 0600 session file.
func TestListOmitsArgs(t *testing.T) {
	dir := t.TempDir()
	st := session.Store{Dir: dir}
	s := &session.Session{
		ID: "1207-155553", Backend: "ssh", Transport: session.TransportSSH, Addr: "127.0.0.1:1",
		Repo: "o/r", Branch: "main", Dir: "/repos/r", Workdir: "~/.rvm/1207-155553/r",
		Args:    []string{"--once", "--note", "Jane Q Public jane.qpublic@example.com /home/janeq/private-project"},
		Created: time.Now(),
	}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	app := &App{Out: out, Err: errb, Store: st}
	if err := app.list(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"Jane Q Public", "jane.qpublic@example.com", "/home/janeq", "--note", "ARGS"} {
		if strings.Contains(out.String(), leak) {
			t.Errorf("ls output contains %q (args printed):\n%s", leak, out.String())
		}
	}
	if !strings.Contains(out.String(), s.ID) || !strings.Contains(out.String(), "o/r@main") {
		t.Errorf("ls output lost session identity:\n%s", out.String())
	}
	// The args must still be persisted: a later attach/log flow does not need
	// them, but rm/pull key off the session file, and the operator owns it.
	if _, err := os.Stat(filepath.Join(dir, s.ID+".json")); err != nil {
		t.Errorf("session file missing after list: %v", err)
	}
}

// TestDoctorUsageOmitsGauntletValues pins that doctor's usage error names the
// problem without echoing the free-form gauntlet values the operator typed.
func TestDoctorUsageOmitsGauntletValues(t *testing.T) {
	app := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	err := app.doctor(context.Background(), []string{"--note", "Jane Q Public jane@example.com"})
	if err == nil {
		t.Fatal("doctor with gauntlet flags succeeded")
	}
	if strings.Contains(err.Error(), "Jane") || strings.Contains(err.Error(), "jane@example.com") {
		t.Errorf("doctor error echoes gauntlet values: %v", err)
	}
	if !strings.Contains(err.Error(), "only --rvm-") {
		t.Errorf("doctor error lost its guidance: %v", err)
	}
}
