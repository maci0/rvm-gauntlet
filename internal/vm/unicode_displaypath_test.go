package vm

import (
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// DisplayPath is the shareable rendering: a $HOME path must collapse to ~/...
// even when $HOME and the path disagree in normalization (macOS reports
// NFD, git/config NFC). Byte prefix matching leaked the full home path.
func TestDisplayPathNFDHome(t *testing.T) {
	home := t.TempDir() + "/café"
	t.Setenv("HOME", home)
	nfdPath := norm.NFD.String(home + "/.ssh/id_ed25519")
	got := textbound.DisplayPath(nfdPath)
	if !strings.HasPrefix(got, "~/") {
		t.Errorf("textbound.DisplayPath(NFD home path) = %q, want ~/...", got)
	}
	if strings.Contains(got, "café") || strings.Contains(got, "cafe") {
		t.Errorf("DisplayPath leaked home component: %q (from %q)", got, nfdPath)
	}
	nfcPath := home + "/.ssh/id_ed25519"
	if got := textbound.DisplayPath(norm.NFD.String(nfcPath)); !strings.HasPrefix(got, "~/") {
		t.Errorf("textbound.DisplayPath(NFD path under NFC home) = %q", got)
	}
}
