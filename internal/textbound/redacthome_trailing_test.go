package textbound

import "testing"

// TestRedactHomeTrailingSeparator: $HOME with a trailing separator (a
// padded HOME env) must still collapse — DisplayPath's Rel rule copes,
// RedactHome's literal match missed it, leaking the username-bearing
// home verbatim into shareable snippets.
func TestRedactHomeTrailingSeparator(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home+"/")
	s := "fatal: cannot change to '" + home + "/proj': No such"
	got := RedactHome(s)
	if got != "fatal: cannot change to '~/proj': No such" {
		t.Errorf("RedactHome(trailing-sep HOME) = %q, want ~/proj collapsed", got)
	}
}
