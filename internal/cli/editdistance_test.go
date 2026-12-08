package cli

import "testing"

// A mistyped --rvm- flag carrying accented letters is still one wrong
// character per accent: rune-wise distance keeps a two-accent near miss
// ("--rvm-mëssäge") within the typo threshold, where byte-wise distance
// counted 4 and let the flag through to gauntlet with no suggestion.
func TestNearRvmFlagAccented(t *testing.T) {
	if got := nearRvmFlag("--rvm-mëssäge=hi"); got != "rvm-message" {
		t.Errorf("nearRvmFlag(--rvm-mëssäge=hi) = %q, want rvm-message", got)
	}
	if got := nearRvmFlag("--rvm-bäckend=ssh"); got != "rvm-backend" {
		t.Errorf("nearRvmFlag(--rvm-bäckend=ssh) = %q, want rvm-backend", got)
	}
	if d := editDistance("rvm-message", "rvm-message"); d != 0 {
		t.Errorf("editDistance identical = %d, want 0", d)
	}
}
