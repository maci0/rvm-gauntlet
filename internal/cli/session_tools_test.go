package cli

import (
	"bytes"
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
)

func TestRenameSession(t *testing.T) {
	var out bytes.Buffer
	a := &App{Out: &out, Err: &bytes.Buffer{}, Store: session.Store{Dir: t.TempDir()}}
	s := &session.Session{ID: "0101-010100", Name: "worker", Backend: "ssh", Labels: []string{"role=demo"}}
	other := &session.Session{ID: "0101-010101", Name: "occupied", Backend: "ssh"}
	for _, s := range []*session.Session{s, other} {
		if err := a.Store.SaveNew(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.dispatch(t.Context(), []string{"rename", s.Name, other.Name}); err == nil {
		t.Fatal("rename accepted a duplicate name")
	}
	if err := a.dispatch(t.Context(), []string{"-o", "json", "rename", s.ID, "renderer"}); err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result["id"] != s.ID || result["name"] != "renderer" {
		t.Fatalf("rename output = %v, %v", result, err)
	}
	got, err := a.Store.Named("renderer")
	if err != nil || got == nil || got.ID != s.ID || !slices.Equal(got.Labels, s.Labels) {
		t.Fatalf("renamed session = %+v, %v", got, err)
	}
	if old, err := a.Store.Named(s.Name); err != nil || old != nil {
		t.Fatalf("old name still resolves: %+v, %v", old, err)
	}
}

func TestDiffSession(t *testing.T) {
	a, s, out := streamCmdFixture(t)
	s.Repo = "example/project"
	s.Workdir = "~/.sortie/" + s.ID + "/project"
	dir := remote.Path(s.Workdir)
	setup := "mkdir -p " + dir + " && cd " + dir + ` &&
git init -q &&
printf 'before\n' > tracked &&
git add tracked &&
git -c user.name=Test -c user.email=test@example.invalid -c commit.gpgsign=false commit -qm base &&
git rev-parse HEAD &&
git config diff.external false &&
printf 'after\n' > tracked &&
printf 'ignored\n' > untracked`
	if err := a.streamCmd(t.Context(), s, setup); err != nil {
		t.Fatal(err)
	}
	s.Base = strings.TrimSpace(out.String())
	if err := a.Store.SaveNew(s); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := a.dispatch(t.Context(), []string{"diff", s.ID}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "-before\n+after\n") || strings.Contains(got, "untracked") {
		t.Fatalf("diff output = %q", got)
	}
}

func TestTopSession(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires Linux ps")
	}
	a, s, out := streamCmdFixture(t)
	if err := a.Store.SaveNew(s); err != nil {
		t.Fatal(err)
	}
	if err := a.dispatch(t.Context(), []string{"top", s.ID}); err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(out.String(), "\n")
	if got := strings.Fields(header); !slices.Equal(got, []string{"PID", "USER", "%CPU", "%MEM", "COMMAND"}) {
		t.Fatalf("top header = %q", header)
	}
}
