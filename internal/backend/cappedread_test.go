package backend

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestReadCappedFileBoundsTrustReads pins the bound on the trust-file
// reads: a runaway/corrupt trusted_folders.toml or settings.json must
// read as errFileTooLarge instead of buffering whole on every launch.
func TestReadCappedFileBoundsTrustReads(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := readCappedFile(p, 4)
	if !errors.Is(err, errFileTooLarge) || b != nil {
		t.Fatalf("oversized: b=%q err=%v, want errFileTooLarge", b, err)
	}
	b, err = readCappedFile(p, 5)
	if err != nil || string(b) != "12345" {
		t.Fatalf("at-cap: b=%q err=%v", b, err)
	}
	if _, err := readCappedFile(p, -1); err == nil {
		t.Fatal("negative limit: want error")
	}
	if _, err := readCappedFile(filepath.Join(t.TempDir(), "absent"), 5); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("absent: err=%v, want ErrNotExist", err)
	}
}
