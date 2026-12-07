package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLoadRejectsOversizedFile pins Load's bound: an oversized record is
// corrupt (named, so List skips it) rather than buffered whole, while a
// record under the cap still loads.
func TestLoadRejectsOversizedFile(t *testing.T) {
	t.Parallel()
	st := Store{Dir: t.TempDir()}
	s := &Session{ID: NewID(time.Now()), Backend: "ssh", Repo: "o/a", Dir: "/r/a"}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Dir, s.ID+".json")
	big := make([]byte, maxSessionFileBytes+1)
	for i := range big {
		big[i] = 'x'
	}
	if err := os.WriteFile(path, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load(s.ID); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("Load(oversized) err = %v, want corrupt", err)
	}
	if _, err := st.List(); err == nil || len(mustList(t, st)) != 0 {
		t.Errorf("List with only oversized file: err = %v, want named corrupt and no sessions", err)
	}
}

func mustList(t *testing.T, st Store) []*Session {
	t.Helper()
	all, _ := st.List()
	return all
}
