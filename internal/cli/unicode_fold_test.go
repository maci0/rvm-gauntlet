package cli

import "testing"

// Fold-equal confusables of a registered ASCII name select that backend:
// strings.ToLower leaves long s unfolded, so the long-s "ssh" would be
// stored verbatim and later fail as unknown while "SSH" works.
func TestBackendNameLongS(t *testing.T) {
	t.Setenv("SORTIE_BACKEND", "")
	f, err := parseRunFlags([]string{"--backend=ſsh", "--host=box", "gauntlet"})
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s ssh: %+v, %v", f, err)
	}
	t.Setenv("SORTIE_BACKEND", "ſSH")
	f, err = parseRunFlags([]string{"gauntlet"})
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s env ssh: %+v, %v", f, err)
	}
}
