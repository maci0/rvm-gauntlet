package backend

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/session"
)

// TestAgyLaunchRerunConverges: launch runs the agy TUI in a detached tmux
// session named sortie-ID. A rerun (the launch step retried after an ambiguous
// failure, or a double-launched sortie) must adopt the live session
// the first attempt started, not fail on the duplicate name and leak the
// first agent. tmux refuses `new-session` with a duplicate name; the
// session already carrying this run's prompt is the launch the rerun
// wanted, so convergence is success.
func TestAgyLaunchRerunConverges(t *testing.T) {
	dir := t.TempDir()
	stub := `#!/bin/sh
# new-session fails when the session name is taken; has-session reports it live.
echo "tmux $*" >> "` + filepath.Join(dir, "calls") + `"
case "$1" in
  new-session) echo "duplicate session: sortie-x" >&2; exit 1 ;;
  has-session) exit 0 ;;
  *) exit 0 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	// agy binary must merely exist (launch only LookPaths it).
	if err := os.WriteFile(filepath.Join(dir, "agy"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	home := t.TempDir()
	t.Setenv("HOME", home)
	settings := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session.Session{ID: "1207-150000", Dir: dir, Repo: "o/r"}
	if err := (agy{}).launch(context.Background(), s, "prompt"); err != nil {
		t.Fatalf("rerun launch over its own live tmux session: %v (must converge to success)", err)
	}
	if s.Agent != "sortie-1207-150000" {
		t.Errorf("Agent = %q, want sortie-1207-150000", s.Agent)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if !strings.Contains(string(b), "has-session") {
		t.Errorf("rerun did not verify the existing session over has-session:\n%s", b)
	}
}
