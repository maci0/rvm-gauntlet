package cli

import "testing"

// Non-path tokens trim Unicode whitespace like ASCII: an NBSP-padded or
// BOM-prefixed backend name (clipboard from a Windows editor) selected
// the same backend as the ASCII-padded spelling instead of failing as
// unknown. Path envs keep ASCII-only trim (see vm.KeyPath).
func TestBackendNameUnicodeSpacePadding(t *testing.T) {
	t.Setenv("RVM_BACKEND", "\u00a0SSH\u00a0")
	f, err := parseRunFlags(nil)
	if err != nil || f.backend != "ssh" {
		t.Errorf("NBSP env backend: %+v, %v", f, err)
	}
	t.Setenv("RVM_BACKEND", "")
	f, err = parseRunFlags([]string{"--rvm-backend=\ufeffGROK"})
	if err != nil || f.backend != "grok" {
		t.Errorf("BOM flag backend: %+v, %v", f, err)
	}
	f, err = parseRunFlags([]string{"--rvm-backend=ssh", "--rvm-host=\u00a0box\u00a0"})
	if err != nil || f.backend != "ssh" || f.host != "box" {
		t.Errorf("NBSP host: %+v, %v", f, err)
	}
	// Unicode-space-only flag value is blank after trim: an error like
	// the ASCII-blank case, not a silent backend/host.
	if _, err := parseRunFlags([]string{"--rvm-backend=\u00a0"}); err == nil {
		t.Error("NBSP-only backend value accepted, want error")
	}
}
