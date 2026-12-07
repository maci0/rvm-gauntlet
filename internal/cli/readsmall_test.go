package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// pull's empty-bundle probe must not buffer a whole (up to
// maxBundleBytes) temp to read its header: the read is bounded at
// limit+1, so an oversized bundle still reads as "not header-only".
func TestReadSmallFileBoundsRead(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "bundle")
	big := bytes.Repeat([]byte("# v2 git bundle\n\n"), 1<<16)
	if err := os.WriteFile(full, big, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readSmallFile(full, len("# v2 git bundle\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len("# v2 git bundle\n\n")+1 {
		t.Fatalf("read %d bytes, want limit+1", len(got))
	}
	// Header-only file reads whole and stays within the threshold.
	head := filepath.Join(dir, "head")
	if err := os.WriteFile(head, []byte("# v2 git bundle\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = readSmallFile(head, len("# v2 git bundle\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# v2 git bundle\n\n" {
		t.Fatalf("head = %q", got)
	}
	if _, err := readSmallFile(filepath.Join(dir, "missing"), 1); err == nil {
		t.Fatal("missing file: want error")
	}
}
