package session

import (
	"testing"
	"time"
)

// TestListTieBreakOnID: sessions sharing one Created instant (same-second launches)
// must list in ID order regardless of filesystem ReadDir order, so Resolve picks the
// same session on every run. Created-descending primary order is unchanged.
func TestListTieBreakOnID(t *testing.T) {
	t.Parallel()
	st := Store{Dir: t.TempDir()}
	same := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	older := same.Add(-time.Hour)
	for _, id := range []string{"20261207-150002", "20261207-150000", "20261207-150001"} {
		if err := st.Save(&Session{ID: id, Backend: "ssh", Created: same}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Save(&Session{ID: "20261207-140000", Backend: "ssh", Created: older}); err != nil {
		t.Fatal(err)
	}
	all, err := st.List()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"20261207-150000", "20261207-150001", "20261207-150002", "20261207-140000"}
	if len(all) != len(want) {
		t.Fatalf("List = %d sessions, want %d", len(all), len(want))
	}
	for i, w := range want {
		if all[i].ID != w {
			t.Errorf("List[%d] = %s, want %s (full order %v)", i, all[i].ID, w, ids(all))
		}
	}
	// Resolve with no repo and multiple sessions must stay ambiguous (no accidental pick),
	// and with an ID must return exactly that session — both independent of listing order.
	if _, err := st.Resolve("", ""); err == nil {
		t.Error("Resolve(\"\",\"\") with 4 sessions succeeded, want ambiguity error")
	}
	s, err := st.Resolve("20261207-150001", "")
	if err != nil || s.ID != "20261207-150001" {
		t.Errorf("Resolve by ID = %+v, %v", s, err)
	}
}

func ids(ss []*Session) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}
