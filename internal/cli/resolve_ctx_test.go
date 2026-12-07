package cli

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// TestResolveExplicitIDSkipsRepoLookup: an explicit session id must
// resolve without the repo-top git lookup — a hung git or a cancelled
// ctx must not block a command that already named its session. The
// stubbed lookup fails the test if it is ever called on this path.
func TestResolveExplicitIDSkipsRepoLookup(t *testing.T) {
	st := session.Store{Dir: t.TempDir()}
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Created: time.Now()}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	app := &App{Store: st}
	old := resolveCtxTop
	resolveCtxTop = func(context.Context) (string, error) {
		return "", errors.New("repo lookup must not run for an explicit id")
	}
	t.Cleanup(func() { resolveCtxTop = old })

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // even a dead ctx must not matter: no lookup happens at all
	got, err := app.resolve(ctx, "1207-150000")
	if err != nil {
		t.Fatalf("resolve(explicit) with cancelled ctx: %v", err)
	}
	if got.ID != "1207-150000" {
		t.Fatalf("resolve(explicit) = %s, want 1207-150000", got.ID)
	}
}

// TestResolveIDLessHonorsCtx: without an id, the repo-top lookup runs
// under the caller's ctx (a stub that would hang forever must be cut
// off by cancellation, falling back to the sole session).
func TestResolveIDLessHonorsCtx(t *testing.T) {
	st := session.Store{Dir: t.TempDir()}
	s := &session.Session{ID: "1207-150000", Backend: "ssh", Created: time.Now()}
	if err := st.Save(s); err != nil {
		t.Fatal(err)
	}
	app := &App{Store: st}
	old := resolveCtxTop
	resolveCtxTop = func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	t.Cleanup(func() { resolveCtxTop = old })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := app.resolve(ctx, "")
	if err != nil {
		t.Fatalf("resolve(id-less) with cancelled ctx: %v", err)
	}
	if got.ID != "1207-150000" {
		t.Fatalf("resolve(id-less) = %s, want the sole session via fallback", got.ID)
	}
}
