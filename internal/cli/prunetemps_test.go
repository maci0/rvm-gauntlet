package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// saveRunLog sweeps stranded per-ID temps before publishing: a killed pull/rm strands its pattern temp (the deferred Remove never
// runs); the next pull/save for that session must sweep the stale
// copy while leaving a fresh one's publish untouched.
func TestPruneLogTempsSweepsStaleSameIDOnly(t *testing.T) {
	dir := t.TempDir()
	id := "20261207-150405"
	stale := filepath.Join(dir, id+".123456.tmp")
	if err := os.WriteFile(stale, []byte("stranded"), 0o600); err != nil {
		t.Fatal(err)
	}
	mt := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, mt, mt); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, id+".654321.tmp")
	if err := os.WriteFile(fresh, []byte("live"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "20261207-150406.123456.tmp")
	if err := os.WriteFile(other, []byte("other session"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, mt, mt); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, id+".log")
	if err := os.WriteFile(log, []byte("published"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(log, mt, mt); err != nil {
		t.Fatal(err)
	}
	textbound.PruneStaleTempsAt(dir, id+".*.tmp", textbound.StaleTempMaxAge, time.Now())
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale same-ID temp kept (stat err %v)", err)
	}
	for _, p := range []string{fresh, other, log} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("file %s swept: %v", p, err)
		}
	}
}
