package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/session"
)

func TestConfigValidateAndView(t *testing.T) {
	const saved = "# preserved\ncurrent_context: lab\ndefaults: {backend: AGY}\ncontexts: {lab: {backend: SSH, host: example.test}}\n"
	path := contextConfigFile(t, saved)
	t.Setenv("SORTIE_BACKEND", "provider")
	store := session.Store{Dir: t.TempDir()}
	var doc map[string]json.RawMessage
	for _, action := range []string{"validate", "view"} {
		out, stderr, code := runJSON(t, store, "-o", "json", "config", action)
		if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &doc) != nil {
			t.Fatalf("config %s = %d, stdout %q, stderr %q", action, code, out, stderr)
		}
		if got, want := keys(doc), fieldNames(schemaFor(t, "config").OutputFields); !slices.Equal(got, want) {
			t.Fatalf("config %s fields = %q, want %q", action, got, want)
		}
		if string(doc["valid"]) != "true" || string(doc["exists"]) != "true" {
			t.Fatalf("config %s result = %q", action, out)
		}
	}
	var cfg sortieConfig
	if json.Unmarshal(doc["config"], &cfg) != nil || cfg.Defaults.Backend != "agy" || cfg.Contexts["lab"].Backend != "ssh" || cfg.CurrentContext != "lab" {
		t.Fatalf("config view = %+v", cfg)
	}
	out, stderr, code := runJSON(t, store, "config", "view")
	if code != 0 || stderr != "" || !strings.Contains(out, "current_context: lab\n") {
		t.Fatalf("config view = %d, %q, %q", code, out, stderr)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != saved {
		t.Fatalf("config commands changed the saved file: %q, %v", data, err)
	}
	if err := os.WriteFile(path, []byte("secret: never-print-this"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = runJSON(t, store, "-o", "json", "config", "validate")
	if code != 2 || out != "" || strings.Contains(stderr, "never-print-this") {
		t.Fatalf("invalid config validate = %d, %q, %q", code, out, stderr)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = runJSON(t, store, "-o", "json", "config", "validate")
	if code != 0 || stderr != "" || !strings.Contains(out, `"exists":false,"valid":true,"config":null`) {
		t.Fatalf("missing config validate = %d, %q, %q", code, out, stderr)
	}
}
