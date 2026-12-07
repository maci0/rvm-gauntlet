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
		if err := validateID(id); err == nil {
			t.Errorf("validateID(%q) succeeded", id)
		}
	}
	for _, id := range []string{"20261207-150405", "doctor", "t", "1207-120000"} {
		if err := validateID(id); err != nil {
			t.Errorf("validateID(%q) = %v", id, err)
		}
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
