package session

import (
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

func TestResolveNFDDir(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	t0 := time.Now()
	nfc := "/r/café"
	nfd := "/r/café"
	if err := st.Save(&Session{ID: NewID(t0), Dir: nfc, Created: t0}); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{nfd, nfc, nfd + "/"} {
		s, err := st.Resolve("", dir)
		if err != nil || s.Dir != nfc {
			t.Errorf("Resolve(%q) = %v, %v; want dir %q", dir, s, err, nfc)
		}
	}
	if _, err := st.Resolve("", "/r/cafex"); err == nil {
		t.Error("Resolve matched a different repo")
	}
}

func TestSaveRejectsNonUTF8Dir(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	bad := string([]byte{0xff, 0xfe}) + "/repo"
	s := &Session{ID: NewID(time.Now()), Dir: bad}
	if err := st.Save(s); err == nil {
		t.Fatal("Save accepted a non-UTF-8 dir that JSON would corrupt to U+FFFD")
	}
	if st.Exists(s.ID) {
		t.Error("Save wrote a corrupt session file")
	}
	ok := &Session{ID: NewID(time.Now()), Dir: " /r/café", Branch: "café"}
	if err := st.Save(ok); err != nil {
		t.Fatal(err)
	}
	got, err := st.Load(ok.ID)
	if err != nil || got.Dir != ok.Dir || got.Branch != ok.Branch {
		t.Errorf("round-trip = %+v, %v; want dir %q branch %q", got, err, ok.Dir, ok.Branch)
	}
}
