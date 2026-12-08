package backend

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// A long agy's log must not buffer whole on every Status poll: the tail
// window keeps the refusal markers while bounding the read.
func TestAgyLogTailBoundsRead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	id := "20260701-000000"
	pad := bytes.Repeat([]byte("x"), (1<<20)+4096)
	log := append(append([]byte{}, pad...), []byte("\nRESOURCE_EXHAUSTED refused\n")...)
	if err := os.MkdirAll(filepath.Join(dir, "rvm-gauntlet", "agy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agyLogPath(&session.Session{ID: id}), log, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := agyLogTail(&session.Session{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > maxAgyLogBytes {
		t.Fatalf("tail = %d bytes, want <= %d", len(got), maxAgyLogBytes)
	}
	if !bytes.Contains(got, []byte("RESOURCE_EXHAUSTED")) {
		t.Fatal("tail lost the refusal marker at the end of the log")
	}
	// Short log reads whole.
	short := filepath.Join(dir, "short")
	if err := os.MkdirAll(short, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agyLogPath(&session.Session{ID: "short1"}), []byte("Failed to send message\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = agyLogTail(&session.Session{ID: "short1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "Failed to send message") {
		t.Fatalf("short tail = %q", got)
	}
	// Missing log errors (Status maps it to Unknown).
	if _, err := agyLogTail(&session.Session{ID: "missing1"}); err == nil {
		t.Fatal("missing log: want error")
	}
}
