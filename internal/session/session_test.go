package session

import (
	"sync"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	a := &Session{ID: NewID(t0), Backend: "grok", Repo: "o/a", Dir: "/r/a", Created: t0}
	b := &Session{ID: NewID(t0.Add(time.Minute)), Backend: "ssh", Repo: "o/b", Dir: "/r/b", Created: t0.Add(time.Minute)}
	for _, s := range []*Session{a, b} {
		if err := st.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	all, err := st.List()
	if err != nil || len(all) != 2 || all[0].ID != b.ID {
		t.Fatalf("List = %v, %v; want newest (%s) first", all, err, b.ID)
	}
	for _, tc := range []struct{ id, dir, want string }{
		{"", "/r/a", a.ID},   // newest for this repo
		{a.ID, "/r/b", a.ID}, // explicit id wins
	} {
		s, err := st.Resolve(tc.id, tc.dir)
		if err != nil || s.ID != tc.want {
			t.Errorf("Resolve(%q, %q) = %v, %v; want %s", tc.id, tc.dir, s, err, tc.want)
		}
	}
	if err := st.Remove(a.ID); err != nil || st.Exists(a.ID) {
		t.Errorf("Remove: %v, still exists %v", err, st.Exists(a.ID))
	}
	if err := st.Remove(a.ID); err != nil {
		t.Errorf("Remove of a missing session: %v", err)
	}
	if _, err := st.Load(a.ID); err == nil {
		t.Error("Load of a removed session succeeded")
	}
}

func TestResolveNeverCrossesRepos(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Now()
	for i, dir := range []string{"/r/a", "/r/b"} {
		if err := st.Save(&Session{ID: NewID(t0.Add(time.Duration(i) * time.Second)), Dir: dir, Created: t0}); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := st.Resolve("", "/r/c"); err == nil {
		t.Errorf("Resolve for a repo without sessions picked %s", s.ID)
	}
	if s, err := st.Resolve("", ""); err == nil {
		t.Errorf("Resolve outside a repo with two sessions picked %s", s.ID)
	}
}

func TestResolveEmpty(t *testing.T) {
	if _, err := (Store{Dir: t.TempDir()}).Resolve("", ""); err == nil {
		t.Error("Resolve on an empty store succeeded")
	}
}

func TestCreateConcurrent(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Date(2026, 12, 7, 18, 22, 52, 0, time.UTC)
	const n = 8
	ids := make(chan string, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			s := &Session{Created: t0}
			if err := st.Create(s); err != nil {
				t.Error(err)
			}
			ids <- s.ID
		})
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("ID %s given twice", id)
		}
		seen[id] = true
	}
	if all, err := st.List(); err != nil || len(all) != n {
		t.Errorf("List = %d sessions, %v; want %d", len(all), err, n)
	}
}
