package cli

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

// The scratch-index path must reach the EXIT trap through a variable, never
// spliced into the trap string: q is single-quoted (or "$HOME"/'…'), and
// embedding it breaks quoting for paths containing a single quote.
func TestWorktreeCmdTrapVar(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	s := &session.Session{ID: "0101-000000", Workdir: "~/repo"}
	cmd := worktreeCmd(s)
	if !strings.Contains(cmd, "trap 'rm -f \"$WIP_IDX\" \"$WIP_IDX.lock\"' EXIT") {
		t.Fatalf("trap does not reference $WIP_IDX: %s", cmd)
	}
	// The whole command must at least parse under bash.
	c := exec.Command("bash", "-n", "-c", cmd+" && { t=x; echo \"$t\"; }")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("worktreeCmd fails bash -n: %v\n%s\n%s", err, cmd, out)
	}
}
