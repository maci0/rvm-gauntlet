package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRestoreCopiedStore is the automated sample-restore docs/recovery.md
// claims: a byte-for-byte copy of the state dir (what a home backup
// provides) loads in a store at a different path — session files carry no
// store-dir path, locks, or machine-local absolute state beyond the
// recorded repo dir. Logs/ rides along as plain files beside the JSON.
func TestRestoreCopiedStore(t *testing.T) {
	t.Parallel()
	src := Store{Dir: filepath.Join(t.TempDir(), "state", "rvm-gauntlet")}
	t0 := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	a := &Session{ID: NewID(t0), Backend: "ssh", Repo: "o/a", Dir: "/r/a", Transport: TransportSSH, Addr: "box:22", Base: "abc1234", Created: t0}
	b := &Session{ID: NewID(t0.Add(time.Hour)), Backend: "grok", Repo: "o/b", Dir: "/r/b", Created: t0.Add(time.Hour)}
	if err := src.Save(a); err != nil {
		t.Fatal(err)
	}
	if err := src.Save(b); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(src.Dir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, a.ID+".log"), []byte("review log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, a.ID+".dropped"), []byte("deadbeef dropped\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Restore: copy the tree to a fresh location, as a home backup would.
	dstDir := filepath.Join(t.TempDir(), "restored", "rvm-gauntlet")
	var cpErr error
	err := filepath.WalkDir(src.Dir, func(p string, de os.DirEntry, err error) error {
		if err != nil || cpErr != nil {
			return err
		}
		rel, rerr := filepath.Rel(src.Dir, p)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(dstDir, rel)
		if de.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	restored := Store{Dir: dstDir}
	all, err := restored.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("restored List = %d sessions, want 2", len(all))
	}
	loaded, err := restored.Load(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Repo != a.Repo || loaded.Addr != a.Addr || loaded.Base != a.Base {
		t.Errorf("restored session = %+v, want repo/addr/base of %+v", loaded, a)
	}
	if got, err := os.ReadFile(filepath.Join(dstDir, "logs", a.ID+".log")); err != nil || string(got) != "review log\n" {
		t.Errorf("restored log = %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dstDir, "logs", a.ID+".dropped")); err != nil || string(got) != "deadbeef dropped\n" {
		t.Errorf("restored dropped evidence = %q, %v", got, err)
	}
	// A mode-widening restore (cp/tar without -p) is refused by Load's
	// ownership guard until re-tightened — the runbook step in
	// docs/recovery.md. Pin both halves: widened refuses, chmod loads.
	if err := os.Chmod(filepath.Join(dstDir, a.ID+".json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.Load(a.ID); err == nil {
		t.Error("widened restored session loaded, want refusal until chmod 600")
	}
	if err := os.Chmod(filepath.Join(dstDir, a.ID+".json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.Load(a.ID); err != nil {
		t.Errorf("re-tightened restored session: %v", err)
	}
	// Restored state stays writable through the durable save path.
	if err := restored.Save(loaded); err != nil {
		t.Errorf("Save into restored store: %v", err)
	}
}
