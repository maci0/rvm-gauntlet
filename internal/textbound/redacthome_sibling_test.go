package textbound

import "testing"

// TestRedactHomeSkipsSiblingPrefix: a path merely sharing $HOME as a byte
// prefix (…/home2 when $HOME is …/home) is not under $HOME, so RedactHome
// must leave it alone (the same sibling rule DisplayPath applies via Rel).
// Collapsing it to ~2/… misnames a non-home path as home-relative.
func TestRedactHomeSkipsSiblingPrefix(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sibling := home + "2/repo"
	if got := RedactHome(sibling); got != sibling {
		t.Errorf("RedactHome(%q) = %q, want unchanged (sibling of $HOME, not under it)", sibling, got)
	}
	// The home path itself and a child still collapse.
	if got := RedactHome("cd " + home); got != "cd ~" {
		t.Errorf("RedactHome(home) = %q, want %q", got, "cd ~")
	}
	if got := RedactHome("cd " + home + "/x"); got != "cd ~/x" {
		t.Errorf("RedactHome(child) = %q, want %q", got, "cd ~/x")
	}
}
