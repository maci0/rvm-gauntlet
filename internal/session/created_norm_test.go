package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

// Created persisted from a local-zone, monotonic-carrying clock must land in
// the file as the UTC instant: a later run in another zone (or after DST)
// reads the same instant, and List ordering does not depend on TZ.
func TestCreatedNormalizedUTCOnSaveAndLoad(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("tzdata: %v", err)
	}
	// Fall-back repeated hour: 01:30 EDT and 01:30 EST share wall time.
	edt := time.Date(2026, 11, 1, 5, 30, 0, 123000000, time.UTC).In(ny)
	st := Store{Dir: t.TempDir()}
	s := &Session{ID: NewID(edt), Backend: "ssh", Created: edt}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	if s.Created.Location() != time.UTC {
		t.Errorf("Save left Created in %v, want UTC", s.Created.Location())
	}
	b, _ := os.ReadFile(filepath.Join(st.Dir, s.ID+".json"))
	if !strings.Contains(string(b), edt.UTC().Format(time.RFC3339Nano)) && !strings.Contains(string(b), "2026-11-01T05:30:00.123Z") {
		t.Errorf("saved file %s lacks UTC instant %v", b, edt.UTC())
	}
	ls, err := st.Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !ls.Created.Equal(edt) || ls.Created.Location() != time.UTC {
		t.Errorf("loaded Created = %v (%v), want UTC instant %v", ls.Created, ls.Created.Location(), edt.UTC())
	}
	// Legacy file carrying a fixed offset (frozen DST offset) loads as same instant in UTC.
	body := "{\"id\":\"20261207-150000\",\"backend\":\"ssh\",\"created\":\"2026-12-07T10:00:00-05:00\"}\n"
	if err := os.WriteFile(filepath.Join(st.Dir, "20261207-150000.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	leg, err := st.Load("20261207-150000")
	if err != nil {
		t.Fatal(err)
	}
	if leg.Created.Location() != time.UTC || leg.Created.Format("15:04:05") != "15:00:00" {
		t.Errorf("legacy offset Created = %v, want 2026-12-07 15:00 UTC", leg.Created)
	}
}
