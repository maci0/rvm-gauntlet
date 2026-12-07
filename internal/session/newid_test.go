package session

import (
	"testing"
	"time"
	_ "time/tzdata" // embed the zone database: this test must run everywhere, never silently skip
)

// NewID must stay unique and ordered in UTC across DST transitions and year boundaries.
func TestNewIDUTC(t *testing.T) {
	t.Parallel()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("no tzdata (embedded copy too?): %v", err)
	}
	// 2026-11-01 fall-back (zdump: 01:30 occurs in EDT at 05:30Z and again in EST at 06:30Z):
	// both instants share the local wall time the old format used, hence collided.
	edt := time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC).In(ny)
	est := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC).In(ny)
	if edt.Format("150405") != est.Format("150405") {
		t.Fatalf("fixture: local wall times %s and %s differ", edt, est)
	}
	if NewID(edt) == NewID(est) || !(NewID(edt) < NewID(est)) {
		t.Errorf("fall-back IDs collide or misorder: %s, %s", NewID(edt), NewID(est))
	}
	dec26 := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	dec27 := time.Date(2027, 12, 7, 15, 0, 0, 0, time.UTC)
	jan27 := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if NewID(dec26) == NewID(dec27) || !(NewID(dec26) < NewID(jan27)) {
		t.Errorf("year-boundary IDs collide or misorder: %s %s %s", NewID(dec26), NewID(jan27), NewID(dec27))
	}
	if got, want := NewID(edt), edt.UTC().Format("20060102-150405"); got != want {
		t.Errorf("NewID(%v) = %s, want %s", edt, got, want)
	}
}
