package cli

import "testing"

// Fold-equal confusables of a registered ASCII name select that backend:
// strings.ToLower left long s unfolded, so the long-s spelling of "ssh"
// stored verbatim and failed later as unknown backend while "SSH" worked.
func TestBackendNameLongS(t *testing.T) {
	t.Setenv("SORTIE_BACKEND", "")
	f, err := parseRunFlags([]string{"--backend=ſsh", "--host=box"})
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s ssh: %+v, %v", f, err)
	}
	t.Setenv("SORTIE_BACKEND", "ſSH")
	f, err = parseRunFlags(nil)
	if err != nil || f.backend != "ssh" {
		t.Errorf("long-s env ssh: %+v, %v", f, err)
	}
}
