package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if err := f.run("wait", "--interval", "-1s", f.s.ID); err == nil {
		t.Error("wait --interval -1s succeeded")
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
