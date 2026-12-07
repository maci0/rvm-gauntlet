package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A stdout write failure (full disk, file-size limit) must not read as
// success: Main promotes it to exit 1 with a stderr note, for the
// commands whose Fprint errors nobody checks. A read-only file as
// stdout fails every write deterministically (EBADF, no SIGPIPE).
// Sequential on purpose: it swaps the process stdout/stderr.
func TestMainReportsStdoutWriteFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ro")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ro, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	errFile, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = ro, errFile
	code := Main("test", []string{"--version"})
	os.Stdout, os.Stderr = oldOut, oldErr
	if code != 1 {
		t.Errorf("Main(--version) with unwritable stdout = %d, want 1", code)
	}
	if _, err := errFile.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(errFile); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "write stdout:") {
		t.Errorf("stderr = %q, want write-stdout note", buf.String())
	}
	os.Stdout = errFile
	code = Main("test", []string{"--version"})
	os.Stdout = oldOut
	if code != 0 {
		t.Errorf("Main(--version) with writable stdout = %d, want 0", code)
	}
}
