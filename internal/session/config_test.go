package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultStoreXDG(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	t.Setenv("XDG_STATE_HOME", "relstate")
	if got := DefaultStore().Dir; got != "/home/u/.local/state/rvm-gauntlet" {
		t.Errorf("relative XDG_STATE_HOME: Dir = %q", got)
	}
	t.Setenv("XDG_STATE_HOME", " /xdg/state ")
	if got := DefaultStore().Dir; got != "/xdg/state/rvm-gauntlet" {
		t.Errorf("padded absolute XDG_STATE_HOME: Dir = %q", got)
	}
	t.Setenv("XDG_STATE_HOME", "")
	if got := DefaultStore().Dir; got != "/home/u/.local/state/rvm-gauntlet" {
		t.Errorf("empty XDG_STATE_HOME: Dir = %q", got)
	}
}

func TestLoadRejectsUnknownAndMismatched(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	write := func(id, body string) {
		if err := os.WriteFile(filepath.Join(st.Dir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("0101-000000", `{"id":"0101-000000","backend":"grok","bogus":1}`)
	if _, err := st.Load("0101-000000"); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("unknown key: err = %v, want corrupt", err)
	}
	write("0102-000000", `{"id":"0102-000000","backend":"bogus"}`)
	if _, err := st.Load("0102-000000"); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("unknown backend: err = %v, want corrupt", err)
	}
	write("0103-000000", `{"id":"other","backend":"grok"}`)
	if _, err := st.Load("0103-000000"); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("id mismatch: err = %v, want corrupt", err)
	}
	write("0104-000000", `{"id":"0104-000000","backend":"grok","transport":"carrier-pigeon"}`)
	if _, err := st.Load("0104-000000"); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("unknown transport: err = %v, want corrupt", err)
	}
	write("0105-000000", `{"id":"0105-000000","backend":"grok"}`)
	if _, err := st.Load("0105-000000"); err != nil {
		t.Errorf("legacy empty transport: %v", err)
	}
}
