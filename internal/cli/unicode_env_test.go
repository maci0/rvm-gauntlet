package cli

import "testing"

// Non-path tokens trim Unicode whitespace like ASCII: an NBSP-padded or
// BOM-prefixed backend name (pasted from a Windows editor) selects the
// same backend as the ASCII-padded spelling, not fail as unknown. Path
// envs keep ASCII-only trim (see vm.KeyPath).
func TestBackendNameUnicodeSpacePadding(t *testing.T) {
	t.Setenv("SORTIE_BACKEND", "\u00a0SSH\u00a0")
	f, err := parseRunFlags([]string{"gauntlet"})
	if err != nil || f.backend != "ssh" {
		t.Errorf("NBSP env backend: %+v, %v", f, err)
	}
	t.Setenv("SORTIE_BACKEND", "")
	f, err = parseRunFlags([]string{"--backend=\ufeffGROK", "gauntlet"})
	if err != nil || f.backend != "grok" {
		t.Errorf("BOM flag backend: %+v, %v", f, err)
	}
	f, err = parseRunFlags([]string{"--backend=ssh", "--host=\u00a0box\u00a0", "gauntlet"})
	if err != nil || f.backend != "ssh" || f.host != "box" {
		t.Errorf("NBSP host: %+v, %v", f, err)
	}
	// A Unicode-space-only flag value is blank after trim: an error, as
	// for ASCII blank, not a silent backend/host.
	if _, err := parseRunFlags([]string{"--backend=\u00a0"}); err == nil {
		t.Error("NBSP-only backend value accepted, want error")
	}
}

// --env-file gets the ASCII-only trim path env vars get: an NBSP or BOM at either end is part of the
// file name. A script path PROFILE is taken verbatim. Token flags (backend, host) still trim Unicode
// padding.
func TestPathFlagsKeepUnicodeEdges(t *testing.T) {
	f, err := parseRunFlags([]string{"--env-file", "\ufeffenv\u00a0 ", "--host=\u00a0box\ufeff", "--backend=ssh", "\u00a0./p.sh "})
	if err != nil {
		t.Fatal(err)
	}
	if f.profileFile != "\u00a0./p.sh " || f.envFile != "\ufeffenv\u00a0" || f.host != "box" {
		t.Fatalf("profileFile %q envFile %q host %q; want paths with their Unicode edges, host trimmed", f.profileFile, f.envFile, f.host)
	}
}
