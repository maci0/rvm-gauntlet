package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWaitGoneAndBadInterval(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.remoteD, "exit-code")); err != nil {
		t.Fatal(err)
	}
	if err := f.run("wait", "--interval", "10ms", f.s.ID); err == nil || !strings.Contains(err.Error(), "no run on the machine") {
		t.Errorf("wait gone = %v, want no-run refusal", err)
	}
	if err := f.run("wait", "--interval", "0s", f.s.ID); err == nil || !strings.Contains(err.Error(), "positive") {
		t.Errorf("wait --interval 0s = %v, want positive refusal", err)
	}
	if err := f.run("wait", "--interval", "-1s", f.s.ID); err == nil || !strings.Contains(err.Error(), "positive") {
		t.Errorf("wait --interval -1s = %v, want positive refusal", err)
	}
}

// TestWaitRejectsCorruptExitCode: the exit-code file is remote-controlled text
// that wait parses into its own process exit status. A non-numeric value must
// error (not poll forever), and 256 must error — returning exitCode(256) would
// truncate to 0 (success) in os.Exit, masking a failed run as passed.
func TestWaitRejectsCorruptExitCode(t *testing.T) {
	for _, body := range []string{"bogus\n", "256\n", "-1\n"} {
		f := newFixture(t)
		if err := os.WriteFile(filepath.Join(f.remoteD, "exit-code"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		// Virtual sleep: a regression that polls instead of refusing must
		// fail fast (cancelled ctx) rather than hang the suite.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		f.app.Sleep = func(context.Context, time.Duration) error { return context.Canceled }
		if err := f.app.dispatch(ctx, []string{"wait", "--interval", "1ms", f.s.ID}); err == nil {
			t.Errorf("wait with exit-code %q succeeded, want refusal", body)
		}
	}
}

func TestRemoveAllAndArgConflict(t *testing.T) {
	f := newFixture(t)
	if err := f.run("rm", "--all", f.s.ID); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("rm --all + ID = %v, want conflict refusal", err)
	}
	if err := f.run("rm", "--force", "--all"); err != nil {
		t.Fatalf("rm --force --all: %v", err)
	}
	if f.app.Store.Exists(f.s.ID) {
		t.Error("rm --all kept the session")
	}
}
