package vm

import (
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

// DisplayPath is the shareable rendering: a $HOME path must collapse to ~/...
// even when $HOME and the path disagree in normalization (macOS reports
// NFD, git/config NFC). Byte prefix matching leaked the full home path.
func TestDisplayPathNFDHome(t *testing.T) {
	home := t.TempDir() + "/café"
	t.Setenv("HOME", home)
	nfdPath := norm.NFD.String(home + "/.ssh/id_ed25519")
	got := DisplayPath(nfdPath)
	if !strings.HasPrefix(got, "~/") {
		t.Errorf("DisplayPath(NFD home path) = %q, want ~/...", got)
	}
	if strings.Contains(got, "café") || strings.Contains(got, "cafe") {
		t.Errorf("DisplayPath leaked home component: %q (from %q)", got, nfdPath)
	}
	nfcPath := home + "/.ssh/id_ed25519"
	if got := DisplayPath(norm.NFD.String(nfcPath)); !strings.HasPrefix(got, "~/") {
		t.Errorf("DisplayPath(NFD path under NFC home) = %q", got)
	}
}
