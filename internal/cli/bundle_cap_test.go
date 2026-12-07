package cli

import (
	"os"
	"testing"
)

func TestCappedFileBoundsBundle(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "bundle-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := &cappedFile{f: f, limit: 8}
	if n, err := c.Write([]byte("12345678")); err != nil || n != 8 {
		t.Fatalf("write at cap = %d, %v; want 8, nil", n, err)
	}
	if _, err := c.Write([]byte("9")); err == nil {
		t.Error("write past cap succeeded, want error")
	}
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 8 {
		t.Errorf("file size = %d, want 8 (over-cap bytes not written)", info.Size())
	}
}
