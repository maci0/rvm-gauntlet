package remote

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// FuzzRenderVarsQuoting fuzzes Render (with Quote/Path), the sole quoting
// boundary between operator/session-controlled strings (repo, branch, git
// identity, workdir, forwarded gauntlet args) and the login shell that
// sources the rendered vars file on the machine. A quoting miss is remote
// command execution by a crafted branch name, git identity, or gauntlet
// argument, so the harness crosses the real trust boundary: it renders,
// runs the output under bash with a fixed probe, and requires every
// variable and argument to come back byte-identical (after Path's
// documented ~ expansion). Any breakout changes a value, the value count,
// or the output — all asserted. Quote is POSIX single-quoting, valid in
// both bash and zsh; bash is the in-tree oracle (see TestRunScript).
func FuzzRenderVarsQuoting(f *testing.F) {
	add := func(id, dir, repo, branch, workdir, gn, ge, release, a1, a2 string, have, keep, cloud bool) {
		f.Add(id, dir, repo, branch, workdir, gn, ge, release, a1, a2, have, keep, cloud)
	}
	add("20261207-150405", "~/.rvm/20261207-150405", "o/r", "main", "~/work", "O'Brien", "o@example.com", "~/.rvm-release",
		"-r", "--x=$(touch pwned)", true, false, true)
	add("id1", "~/.rvm/id1", "o/r", "it's a branch", "~", "a b", "e@x", "~",
		"it's quoted", "`touch pwned`", false, true, false)
	add("", "~", "", "", "~/", "", "", "",
		"", "", false, false, false)
	add("a\nb", "/abs/path", "o/r", "-dash", "/w", "a\rb", "g\te", "~/a'b",
		"a\nb", "; touch pwned; echo '", true, true, true)
	add("~/.rvm/x", "~/a b", "own'er/repo", "feat/$(id)", "~/caf\u00e9", "\u202eevil", "e", "/abs",
		"=cmd", "a\\", true, false, false)
	add("'", "'", "'", "'", "'", "'", "'", "'",
		"'", "''", false, false, false)
	add("%s%d%n", "/tmp/%s", "o/r", "b", "/w", "100%", "e", "~/.r",
		"%s", "$(touch pwned)'\"`touch pwned2`\"", true, true, false)
	add("\xff\xfe", "/r\xffepo", "o/r", "br\xc3\x28", "/w\x80", "n\xff", "e", "~/x\xff",
		"\xff", "a\x01b", false, false, true)

	bashPath, bashErr := exec.LookPath("bash")
	f.Fuzz(func(t *testing.T, id, dir, repo, branch, workdir, gn, ge, release, a1, a2 string, have, keep, cloud bool) {
		if bashErr != nil {
			t.Skipf("bash: %v", bashErr)
		}
		fields := []string{id, dir, repo, branch, workdir, gn, ge, release, a1, a2}
		for _, s := range fields {
			// NUL cannot cross execve argv (nor appear in a CLI arg or
			// git field), so bash can never receive it; skip, not fail.
			if len(s) > 1024 || strings.ContainsRune(s, 0) {
				return
			}
		}
		vars := Vars{ID: id, Dir: dir, Repo: repo, Branch: branch, Workdir: workdir,
			GitName: gn, GitEmail: ge, HaveKey: have, Keep: keep, Cloud: cloud,
			Release: release, Args: []string{a1, a2}}
		rendered := vars.Render()
		// Probe: print each scalar, then each arg, NUL-separated. printf
		// reuses the format per operand, so one call covers the scalars.
		script := string(rendered) +
			`printf '%s\0' "$ID" "$D" "$REPO" "$BRANCH" "$WORKDIR" "$GN" "$GE" "$HAVE_KEY" "$KEEP" "$CLOUD" "$RELEASE"` + "\n" +
			`for a in "${ARGS[@]}"; do printf '%s\0' "$a"; done` + "\n"
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bashPath, "-c", script)
		cmd.Env = []string{"HOME=/home/fuzz", "PATH=/usr/bin:/bin"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("rendered vars failed to run under bash: %v\n%s", err, rendered)
		}
		opt := func(on bool) string {
			if on {
				return "1"
			}
			return ""
		}
		wantPath := func(p string) string {
			if p == "~" {
				return "/home/fuzz"
			}
			if rest, ok := strings.CutPrefix(p, "~/"); ok {
				return "/home/fuzz/" + rest
			}
			return p
		}
		want := []string{id, wantPath(dir), repo, branch, wantPath(workdir), gn, ge,
			opt(have), opt(keep), opt(cloud), wantPath(release), a1, a2}
		parts := strings.Split(string(out), "\x00")
		if len(parts) != len(want)+1 || parts[len(parts)-1] != "" {
			t.Fatalf("probe returned %d values, want %d (quoting breakout?)\nrendered:\n%s\nout: %q", len(parts)-1, len(want), rendered, out)
		}
		for i := range want {
			if parts[i] != want[i] {
				t.Fatalf("value %d round-trip mismatch: got %q want %q\nrendered:\n%s", i, parts[i], want[i], rendered)
			}
		}
	})
}
