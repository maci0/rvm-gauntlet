package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderRoundTripThroughBash(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	vars := Vars{
		ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "fea'ture", Workdir: "~/work dir",
		GitName: "O'Brien $(touch pwned)", GitEmail: "o@example.com",
		HaveKey: true, Keep: false, Cloud: true, Release: "~/.sortie-release",
		Args: []string{"a'b", "$(touch pwned2)", "--x=y z", ""},
	}
	rendered := vars.Render()
	if err := os.WriteFile(filepath.Join(dir, "vars"), rendered, 0o600); err != nil {
		t.Fatal(err)
	}
	script := ". \"$1/vars\"\nprintf '%s\\n' \"$ID\" \"$D\" \"$REPO\" \"$BRANCH\" \"$WORKDIR\" \"$GN\" \"$GE\" \"$HAVE_KEY\" \"$KEEP\" \"$CLOUD\" \"$RELEASE\" \"${#ARGS[@]}\"\nprintf '%s\\n' \"${ARGS[@]}\"\n"
	cmd := exec.Command("bash", "-c", script, "bash", dir)
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bash render: %v\n%s", err, out)
	}
	want := strings.Join([]string{
		"id1", home + "/.sortie/id1", "o/r", "fea'ture", home + "/work dir",
		"O'Brien $(touch pwned)", "o@example.com", "1", "", "1", home + "/.sortie-release",
		"4", "a'b", "$(touch pwned2)", "--x=y z", "",
	}, "\n") + "\n"
	if string(out) != want {
		t.Errorf("render roundtrip:\n%s\nwant:\n%s", out, want)
	}
	for _, p := range []string{filepath.Join(home, "pwned"), filepath.Join(dir, "pwned"), filepath.Join(home, "pwned2"), filepath.Join(dir, "pwned2"), "pwned", "pwned2"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("rendered vars %q executed an injected touch (%s)", rendered, p)
		}
	}
}

func TestQuoteAndPathEdges(t *testing.T) {
	for in, want := range map[string]string{
		"":         "''",
		"plain":    "'plain'",
		"a'b'c":    `'a'\''b'\''c'`,
		"$HOME/x":  `'$HOME/x'`,
		"`x`":      "'`x`'",
		"a\nb":     "'a\nb'",
		"~other/x": "'~other/x'",
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"~/":        `"$HOME"/''`,
		"~root/x":   "'~root/x'",
		"/abs/path": "'/abs/path'",
		"relative":  "'relative'",
		"~/a b":     `"$HOME"/'a b'`,
	} {
		if got := Path(in); got != want {
			t.Errorf("Path(%q) = %s, want %s", in, got, want)
		}
	}
}
