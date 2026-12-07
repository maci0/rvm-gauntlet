package vm

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestDisplayPathCollapsesHome pins that shareable path rendering never leaks
// a username-bearing home directory: $HOME paths become ~/..., others keep
// only trailing components.
func TestDisplayPathCollapsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cases := map[string]string{
		filepath.Join(home, ".ssh", "id_ed25519"):         "~/.ssh/id_ed25519",
		filepath.Join(home, ".ssh", "id_ed25519.pub"):     "~/.ssh/id_ed25519.pub",
		filepath.Join(home, ".microagent", "config.toml"): "~/.microagent/config.toml",
		home:                     "~",
		"/keys/id_ed25519":       "keys/id_ed25519",
		"/somewhere/custom.toml": "somewhere/custom.toml",
		"relative.toml":          "relative.toml",
		filepath.Join(home, ".rvm", "1207-163522", "microagent.toml"): "~/.rvm/1207-163522/microagent.toml",
	}
	for in, want := range cases {
		if got := DisplayPath(in); got != want {
			t.Errorf("DisplayPath(%q) = %q, want %q", in, got, want)
		}
		if strings.Contains(DisplayPath(in), home) {
			t.Errorf("DisplayPath(%q) leaks home %q: %q", in, home, DisplayPath(in))
		}
	}
	if got := DisplayPath("/home/username/.ssh/id_ed25519"); strings.Contains(got, "username") && !strings.HasPrefix(got, "~/") {
		// HOME is a tempdir here, so /home/username is not under it: only the
		// trailing components may survive.
		t.Errorf("DisplayPath leaked username from non-home path: %q", got)
	}
}
