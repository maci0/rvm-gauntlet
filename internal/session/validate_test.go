package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateID(t *testing.T) {
	for _, id := range []string{
		"../../evil", "..", ".", "a/b", `a\b`, "", "-dash",
		"a;b", "a b", "a\nb", "a\x00b", strings.Repeat("a", 65), "é", "a'b",
	} {
		if err := checkID(id); err == nil {
			t.Errorf("checkID(%q) succeeded", id)
		}
	}
	for _, id := range []string{"20261207-150405", "1207-120000"} {
		if err := checkID(id); err != nil {
			t.Errorf("checkID(%q) = %v", id, err)
		}
	}
	// ValidID is the one stored-ID shape gate: NewID and legacy MMDD forms pass,
	// the old regex-only widths (5-7 digit years) and non-dates do not. A session
	// that validate() accepts must round-trip through checkID (Save/Load).
	for _, id := range []string{"20261207-150405", "1207-150405"} {
		if !ValidID(id) {
			t.Errorf("ValidID(%q) = false, want true", id)
		}
	}
	for _, id := range []string{"20261-150405", "202612070-150405", "doctor", "1207-15040"} {
		if ValidID(id) {
			t.Errorf("ValidID(%q) = true, want false", id)
		}
	}
	// Impossible calendar dates have the right digit shape but name no
	// instant: Feb 29 outside a leap year (2026), Feb 30, Apr 31, month 13,
	// hour 24, minute 60. The legacy year-less form keeps Feb 29 (it names
	// some leap year) but still rejects Feb 30.
	for _, id := range []string{
		"20260229-120000", "20260230-120000", "20260431-120000",
		"20261301-120000", "20260101-246000", "20260101-126000",
		"20260001-120000", "20260100-120000",
		"0230-120000", "1301-120000", "1207-240000",
	} {
		if ValidID(id) {
			t.Errorf("ValidID(%q) = true, want false (impossible calendar date)", id)
		}
	}
	for _, id := range []string{"20240229-120000", "0229-120000"} {
		if !ValidID(id) {
			t.Errorf("ValidID(%q) = false, want true (leap day)", id)
		}
	}
	st2 := Store{Dir: t.TempDir()}
	legacy := &Session{ID: "1207-150405", Backend: "ssh", Created: time.Now()}
	if err := st2.Save(legacy); err != nil {
		t.Fatalf("Save legacy ID: %v", err)
	}
	if _, err := st2.Load(legacy.ID); err != nil {
		t.Fatalf("Load legacy ID saved by Save: %v", err)
	}
	st := Store{Dir: t.TempDir()}
	if _, err := st.Load("../x"); err == nil {
		t.Error("Load traversal succeeded")
	}
	if err := st.Save(&Session{ID: "../../evil", Created: time.Now()}); err == nil {
		t.Error("Save traversal succeeded")
	}
	if err := st.Remove("../../evil"); err == nil {
		t.Error("Remove traversal succeeded")
	}
	if st.Exists("../../evil") {
		t.Error("Exists traversal succeeded")
	}
	if err := os.WriteFile(filepath.Join(st.Dir, "legit.json"), []byte(`{"id":"other","backend":"ssh"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load("legit"); err == nil {
		t.Error("Load accepted mismatched stored ID")
	}
	if _, err := st.List(); err == nil {
		t.Error("List accepted mismatched stored ID")
	}
}
