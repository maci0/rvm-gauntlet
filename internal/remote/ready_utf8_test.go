package remote

import (
	"strings"
	"testing"
)

// TestRunScriptReadySummaryUTF8Boundary: the READY summary is capped with
// head -c (bytes): a 4-byte emoji straddling byte 4000 must not print a
// lone lead byte. The summary is piped through iconv -c, which drops the
// split tail, so the printed report stays valid UTF-8.
func TestRunScriptReadySummaryUTF8Boundary(t *testing.T) {
	t.Parallel()
	stub := "#!/bin/bash\nexit 0\n"
	vars := Vars{ID: "id1", Dir: "~/.sortie/id1", Repo: "o/r", Branch: "main", Workdir: "~/work",
		Cloud: true, Keep: true, Release: "~/.sortie-release", Ready: "~/.sortie-ready", ReadyWait: 1}
	ready := []byte(strings.Repeat("a", 3999) + "\U0001f600" + "tail\n")
	home, d := sessionHome(t, vars, stub, map[string][]byte{".sortie-ready": ready})
	out, err := runRunScript(t, home, d, "SHELL=/bin/true")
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
