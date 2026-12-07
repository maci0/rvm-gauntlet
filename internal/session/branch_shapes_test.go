package session

import (
	"os"
	"path/filepath"
	"testing"
)

// A crafted session file carries its branch straight into the remote
// clone/checkout argv (remote.Vars -> setup.sh clone --branch), so
// validate must refuse the same ref shapes gitrepo.ValidBranch refuses
// at Check time on the live path. Before this, "main.lock", "/lead",
// "a@{b}", "@", "a//b", "trail.", "trail/" all loaded cleanly.
func TestLoadRejectsInvalidBranchShapes(t *testing.T) {
	t.Parallel()
	st := Store{Dir: t.TempDir()}
	bad := []string{"main.lock", "/lead", "trail/", "trail.", "a@{b}", "@", "a//b", "-x", "a..b", "a b"}
	for i, b := range bad {
		id := "0101-00000" + string(rune('0'+i))
		body := `{"id":"` + id + `","backend":"ssh","branch":"` + b + `"}`
		if err := os.WriteFile(filepath.Join(st.Dir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Load(id); err == nil {
			t.Errorf("Load accepted branch %q", b)
		}
	}
	good := []string{"main", "feature/x", "caf\u00e9", "\u00a0lead", "a.b", "x.locky", "@x", "x@"}
	for i, b := range good {
		s := &Session{ID: "0201-00000" + string(rune('0'+i)), Backend: "ssh", Branch: b}
		if err := s.validate(); err != nil {
			t.Errorf("validate(good branch %q) = %v", b, err)
		}
	}
}
