package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func contextConfigFile(t *testing.T, data string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SORTIE_BACKEND", "")
	t.Setenv("SORTIE_HOST", "")
	t.Setenv("SORTIE_PROVIDER", "")
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBackendContextCommands(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "relative-state-dir")
	path := contextConfigFile(t, `# Shared host default
defaults:
  host: builder@default.example
contexts:
  provider-lab:
    backend: provider
    provider: lab
  ssh-lab:
    backend: SSH
`)
	command := func(args ...string) contextOutput {
		t.Helper()
		var stdout bytes.Buffer
		a := &App{Out: &stdout, storeFromEnv: true}
		if err := a.dispatch(t.Context(), append([]string{"-o", "json", "context"}, args...)); err != nil {
			t.Fatal(err)
		}
		var out contextOutput
		if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := command("ls"); out.CurrentContext != "" || !slices.Equal(out.Contexts, []string{"provider-lab", "ssh-lab"}) {
		t.Fatalf("context ls = %+v", out)
	}
	if out := command("use", "ssh-lab"); out.CurrentContext != "ssh-lab" || out.Backend != "ssh" || out.Host != "builder@default.example" {
		t.Fatalf("context use = %+v", out)
	}
	if out := command("show"); out.Name != "ssh-lab" || out.Host != "builder@default.example" {
		t.Fatalf("context show = %+v", out)
	}
	if out := command("use", "provider-lab"); out.CurrentContext != "provider-lab" || out.Provider != "lab" || out.Host != "" {
		t.Fatalf("context use = %+v", out)
	}
	if out := command("show", "ssh-lab"); out.Name != "ssh-lab" || out.CurrentContext != "provider-lab" {
		t.Fatalf("context show ssh-lab = %+v", out)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("# Shared host default")) {
		t.Fatalf("context use lost the comment: %s, %v", data, err)
	}
	if err := (&App{}).contextCommand(t.Context(), []string{"use", "missing"}); err == nil {
		t.Fatal("context use accepted an undefined name")
	}
}

func TestBackendContextRunPrecedence(t *testing.T) {
	contextConfigFile(t, `
defaults:
  backend: agy
  host: default.example
  provider: pool
current_context: lab
contexts:
  lab:
    backend: ssh
    host: context.example
`)
	check := func(want backendDefaults, args ...string) {
		t.Helper()
		f, err := parseRunFlags(append(args, "shell"))
		got := backendDefaults{Backend: f.backend, Host: f.host, Provider: f.provider}
		if err != nil || got != want {
			t.Fatalf("parseRunFlags(%q) = %+v, %v, want %+v", args, got, err, want)
		}
	}
	check(backendDefaults{Backend: "ssh", Host: "context.example"})
	t.Setenv("SORTIE_HOST", "env.example")
	check(backendDefaults{Backend: "ssh", Host: "env.example"})
	check(backendDefaults{Backend: "ssh", Host: "flag.example"}, "--host=flag.example")
	t.Setenv("SORTIE_BACKEND", "PROVIDER")
	check(backendDefaults{Backend: "provider", Provider: "pool"})
	t.Setenv("SORTIE_PROVIDER", "env-pool")
	check(backendDefaults{Backend: "provider", Provider: "env-pool"})
	check(backendDefaults{Backend: "provider", Provider: "flag-pool"}, "--provider=flag-pool")
	check(backendDefaults{Backend: "grok"}, "--backend=grok")
}

func TestBackendContextComposePrecedence(t *testing.T) {
	contextConfigFile(t, `
current_context: lab
contexts:
  lab:
    backend: ssh
    host: context.example
`)
	t.Setenv("SORTIE_PROVIDER", "env-pool")
	path := filepath.Join(t.TempDir(), "sortie.yaml")
	if err := os.WriteFile(path, []byte(`
services:
  inherited:
    profile: bench
  override:
    profile: bench
    backend: provider
    provider: service-pool
`), 0o600); err != nil {
		t.Fatal(err)
	}
	jobs, err := manifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 || jobs[0].run.backend != "ssh" || jobs[0].run.host != "context.example" ||
		jobs[1].run.backend != "provider" || jobs[1].run.provider != "service-pool" || jobs[1].run.host != "" {
		t.Fatalf("compose jobs = %+v", jobs)
	}
}

func TestBackendContextMissingOrInvalidConfig(t *testing.T) {
	path := contextConfigFile(t, "")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f, err := parseRunFlags([]string{"shell"})
	if err != nil || f.backend != defaultBackend {
		t.Fatalf("run without config = %+v, %v", f, err)
	}
	for _, data := range []string{
		"defaults: {secret: do-not-print}",
		"defaults: {backend: grok}\n---\n{}\n",
		"current_context: missing\ncontexts: {}",
		"contexts: {lab: {backend: invalid-name}}",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := parseRunFlags([]string{"shell"})
		if err == nil || strings.Contains(err.Error(), "do-not-print") {
			t.Fatalf("run with invalid config returned %v", err)
		}
		if f, err := parseRunFlags([]string{"--help"}); err != nil || !f.help {
			t.Fatalf("run help with invalid config = %+v, %v", f, err)
		}
	}
}
