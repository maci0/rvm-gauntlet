package cli

import "testing"

// NFD spellings: each accent is base + combining mark, so rune-wise
// distance without NFC counted 2 edits per accent and a two-accent
// near miss lost its suggestion. NFC-normalizing first restores
// one-edit-per-accent.
func TestNearRvmFlagNFDAccented(t *testing.T) {
	if got := nearRvmFlag("--rvm-mëssäge=hi"); got != "rvm-message" {
		t.Errorf("nearRvmFlag(NFD) = %q, want rvm-message", got)
	}
	if d := editDistance("mëssäge", "message"); d != 2 {
		t.Errorf("editDistance(NFD) = %d, want 2", d)
	}
}

// Fold-equal confusables of a registered ASCII name select that backend:
// strings.ToLower left long s unfolded, so the long-s spelling of "ssh"
// stored verbatim and failed later as unknown backend while "SSH" worked.
func TestBackendNameLongS(t *testing.T) {
	t.Setenv("RVM_BACKEND", "")
	f, err := parseRunFlags([]string{"--rvm-backend=ſsh", "--rvm-host=box"})
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s ssh: %+v, %v", f, err)
	}
	t.Setenv("RVM_BACKEND", "ſSH")
	f, err = parseRunFlags(nil)
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s env ssh: %+v, %v", f, err)
	}
}
