package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunScriptReadySummaryUTF8Boundary: the READY summary is capped with
// head -c (bytes) — a 4-byte emoji straddling byte 4000 must not print a
// lone lead byte. The summary is piped through iconv -c, which drops the
// split tail, so the printed report stays valid UTF-8.
func TestRunScriptReadySummaryUTF8Boundary(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := filepath.Join(home, ".sortie", "id1")
	for _, p := range []string{filepath.Join(d, "bin"), filepath.Join(home, "work")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub := "#!/bin/bash\nexit 0\n"
	vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
		Cloud: true, Keep: true, Release: "~/.sortie-release", Ready: "~/.sortie-ready", ReadyWait: 1}
	ready := []byte(strings.Repeat("a", 3999) + "\U0001f600" + "tail\n")
	for name, body := range map[string][]byte{
		".sortie/id1/bin/gauntlet": []byte(stub), ".sortie/id1/run.sh": Run(), ".sortie/id1/vars": vars.Render(),
		".sortie-ready": ready,
	} {
		if err := os.WriteFile(filepath.Join(home, name), body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", filepath.Join(d, "run.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "SHELL=/bin/true"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "\xf0") {
		t.Fatalf("READY summary kept split UTF-8 lead byte at the 4000-byte cut:\n%q", out[max(0, len(out)-40):])
	}
	if !strings.Contains(string(out), strings.Repeat("a", 3999)) {
		t.Errorf("READY summary lost its complete prefix, tail: %q", out[max(0, len(out)-40):])
	}
}
