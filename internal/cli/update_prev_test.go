package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestReplaceFileKeepsPrevious pins the bad-release recovery path from
// docs/recovery.md: update keeps the replaced binary beside dst as
// dst+".prev" (replaced on each update), so a bad release is rolled back
// locally without a re-download. A failed replace must leave dst intact.
func TestReplaceFileKeepsPrevious(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "rvm-gauntlet")
	if err := os.WriteFile(src, []byte("new-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if kept, err := replaceFileAt(src, dst, time.Time{}); err != nil || !kept {
		t.Fatalf("replaceFile = kept %v, err %v; want kept=true, err=nil", kept, err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "new-binary" {
		t.Fatalf("dst = %q, %v; want new-binary", b, err)
	}
	prev := dst + ".prev"
	b, err := os.ReadFile(prev)
	if err != nil {
		t.Fatalf("previous binary %s: %v", prev, err)
	}
	if string(b) != "old-binary" {
		t.Errorf("prev = %q, want old-binary", b)
	}
	// Second update: .prev now holds the just-replaced binary, not the
	// original — one generation back is the whole retention promise.
	if err := os.WriteFile(src, []byte("newer-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if kept, err := replaceFileAt(src, dst, time.Time{}); err != nil || !kept {
		t.Fatalf("replaceFile (second) = kept %v, err %v; want kept=true, err=nil", kept, err)
	}
	if b, err := os.ReadFile(prev); err != nil || string(b) != "new-binary" {
		t.Errorf("prev after second update = %q, %v; want new-binary", b, err)
	}
}

// TestReplaceFileRerunSameBinary: re-running replaceFile with the same src
// bytes (double-invoked update, or a retry after a lost response) must
// converge: dst stays installed and .prev keeps the pre-update binary.
// Without the same-bytes guard the rerun hard-links the just-installed
// binary over .prev, destroying the only rollback copy.
func TestReplaceFileRerunSameBinary(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "rvm-gauntlet")
	if err := os.WriteFile(src, []byte("new-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceFileAt(src, dst, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceFileAt(src, dst, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "new-binary" {
		t.Errorf("dst after rerun = %q, %v; want new-binary", b, err)
	}
	if b, err := os.ReadFile(dst + ".prev"); err != nil || string(b) != "old-binary" {
		t.Errorf("prev after same-src rerun = %q, %v; want old-binary (rerun must not clobber rollback copy)", b, err)
	}
}

// TestReplaceFilePrevFailureFailsClosed bracketing case: an unusable .prev fails closed.
func TestReplaceFilePrevFailureFailsClosed(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "rvm-gauntlet")
	if err := os.WriteFile(src, []byte("new-binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	prev := dst + ".prev"
	if err := os.Mkdir(prev, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prev, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceFileAt(src, dst, time.Time{}); err == nil {
		t.Fatal("unusable prev succeeded, want fail-closed")
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "old-binary" {
		t.Errorf("dst = %q, %v; want intact", b, err)
	}
}

// TestEnsureLogDir pins the logs-dir contract both rm paths share: created
// 0700 nested under a missing store dir, and a pre-existing wider dir
// tightened. Durability (parent fsync) is the code's job; this pins the
// observable half.
func TestEnsureLogDir(t *testing.T) {
	store := filepath.Join(t.TempDir(), "state", "rvm-gauntlet")
	logDir := filepath.Join(store, "logs")
	if err := ensureLogDir(logDir); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(logDir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("logs dir mode = %o, want 700", fi.Mode().Perm())
	}
	if err := os.Chmod(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ensureLogDir(logDir); err != nil {
		t.Fatal(err)
	}
	fi, _ = os.Stat(logDir)
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("logs dir mode after widen = %o, want tightened 700", fi.Mode().Perm())
	}
}
