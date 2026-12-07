package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatusSanitizesRemoteRunState(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(filepath.Join(f.remoteD, "exit-code"), []byte("3\nFAKE\x1b[2J\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.run("status", f.s.ID); err != nil {
		t.Fatal(err)
	}
	out := f.out.String()
	if strings.Contains(out, "\x1b") || !strings.Contains(out, "run      exited 3 FAKE") {
		t.Errorf("status leaked remote controls:\n%q", out)
	}
}
