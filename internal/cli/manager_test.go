//go:build unix

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManager(t *testing.T) {
	bin := t.TempDir()
	tool := func(name, body string) string {
		t.Helper()
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Setenv("PATH", bin)
	t.Chdir(bin)
	t.Setenv("VERSION_TEST", "1.4.5")
	tool("git", `for dst do :; done
echo '{"packageManager":"bun@1.4.5"}' > "$dst/package.json"`)
	bun := tool("bun", `case "$1" in
 --version) echo "${VERSION_TEST:-1.4.5}";;
 install) test "$2" = --frozen-lockfile && test "$3" = --ignore-scripts || exit 2
 test ! -e installed && test -z "${FAIL_INSTALL:-}" || exit 3
 echo yes >installed;;
 src/server.ts) test -x "$SORTIE_MANAGER_SORTIE"
 echo 'open https://example.invalid/login#ignored'
 echo 'open http://127.0.0.1:7777/login#test-link'
 echo 'open http://127.0.0.1:7777/login#test-link';;
 *) exit 4;;
esac`)
	for _, name := range []string{"open", "xdg-open"} {
		tool(name, `echo "$1" >>opened
exit "${BROWSER_EXIT:-0}"`)
	}
	var out, logs bytes.Buffer
	a := &App{Out: &out, Err: &logs}
	ctx := t.Context()
	root := t.TempDir()
	t.Setenv("FAIL_INSTALL", "1")
	if _, err := a.managerDir(ctx, root, "v1", bun); err == nil {
		t.Fatal("failed install succeeded")
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatalf("partial cache: %v %v", files, err)
	}
	t.Setenv("FAIL_INSTALL", "")
	dir, err := a.managerDir(ctx, root, "v1", bun)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAIL_INSTALL", "1")
	if _, err := a.managerDir(ctx, root, "v1", bun); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VERSION_TEST", "1.0.0")
	if _, err := a.managerDir(ctx, root, "v1", bun); err == nil {
		t.Fatal("accepted wrong Bun version")
	}
	for _, code := range []string{"0", "1"} {
		t.Setenv("BROWSER_EXIT", code)
		out.Reset()
		if err := a.runManager(ctx, dir, bun); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(logs.String(), "test-link") || strings.Contains(out.String(), "test-link") != (code == "1") {
			t.Fatalf("browser exit %s: unexpected login output", code)
		}
	}
	got, err := os.ReadFile(filepath.Join(bin, "opened"))
	if err != nil || string(got) != strings.Repeat("http://127.0.0.1:7777/login#test-link\n", 2) {
		t.Fatalf("opened %q: %v", got, err)
	}
}
