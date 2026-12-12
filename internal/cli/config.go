package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"gopkg.in/yaml.v3"
)

type backendDefaults struct {
	Backend  string `yaml:"backend" json:"backend"`
	Host     string `yaml:"host" json:"host"`
	Provider string `yaml:"provider" json:"provider"`
}

type sortieConfig struct {
	CurrentContext string                     `yaml:"current_context" json:"current_context"`
	Defaults       backendDefaults            `yaml:"defaults" json:"defaults"`
	Contexts       map[string]backendDefaults `yaml:"contexts" json:"contexts"`
}

func (a *App) configCommand(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0, len(args) == 2 && args[0] == "--file":
		return a.compose(ctx, append(slices.Clone(args), "config"))
	case len(args) != 1 || (args[0] != "validate" && args[0] != "view"):
		return usageErrf("expected config validate, config view or config [--file PATH]")
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	cfg, data, err := loadSortieConfig(path)
	if err != nil {
		return err
	}
	if cfg.Contexts == nil {
		cfg.Contexts = map[string]backendDefaults{}
	}
	path = textbound.DisplayPath(path)
	if a.json {
		result := struct {
			Path   string        `json:"path"`
			Exists bool          `json:"exists"`
			Valid  bool          `json:"valid"`
			Config *sortieConfig `json:"config"`
		}{Path: path, Exists: data != nil, Valid: true}
		if args[0] == "view" {
			result.Config = &cfg
		}
		return a.emit(result)
	}
	if args[0] == "view" {
		enc := yaml.NewEncoder(a.Out)
		enc.SetIndent(2)
		return enc.Encode(cfg)
	}
	if data == nil {
		_, err = fmt.Fprintf(a.Out, "No configuration file at %s. Built-in defaults apply.\n", path)
	} else {
		_, err = fmt.Fprintf(a.Out, "Valid configuration at %s\n", path)
	}
	return err
}

func configPath() (string, error) {
	dir := strings.Trim(os.Getenv("XDG_CONFIG_HOME"), " \t\r\n")
	if dir == "" {
		home, err := textbound.HomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(dir) {
		return "", usageErrf("the configuration directory must be absolute")
	}
	return filepath.Join(dir, "sortie", "config.yaml"), nil
}

func loadSortieConfig(path string) (sortieConfig, []byte, error) {
	var cfg sortieConfig
	file, err := textbound.OpenNoFollowRegular(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil, nil
	}
	if err != nil {
		return cfg, nil, fmt.Errorf("read config.yaml: %w", textbound.RedactFSErr(err))
	}
	defer file.Close()
	const maxConfigBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil {
		return cfg, nil, fmt.Errorf("read config.yaml: %w", textbound.RedactFSErr(err))
	}
	if len(data) > maxConfigBytes {
		return cfg, nil, usageErrf("config.yaml exceeds 1 MiB")
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	decoded := &cfg
	if err := d.Decode(&decoded); err == io.EOF {
		return cfg, data, nil
	} else if err != nil || decoded == nil || d.Decode(new(any)) != io.EOF {
		return cfg, nil, usageErrf("invalid config.yaml: expected one YAML mapping with known fields")
	}
	if err := cfg.Defaults.normalize(); err != nil {
		return cfg, nil, err
	}
	for name, defaults := range cfg.Contexts {
		if !session.ValidName(name) {
			return cfg, nil, usageErrf("invalid context name in config.yaml")
		}
		if err := defaults.normalize(); err != nil {
			return cfg, nil, err
		}
		cfg.Contexts[name] = defaults
	}
	if _, found := cfg.Contexts[cfg.CurrentContext]; cfg.CurrentContext != "" && !found {
		return cfg, nil, usageErrf("current_context in config.yaml must name a defined context")
	}
	return cfg, data, nil
}

func (d *backendDefaults) normalize() error {
	d.Backend = foldBackendName(textbound.TrimEnvToken(d.Backend))
	d.Host = textbound.TrimEnvToken(d.Host)
	d.Provider = foldBackendName(textbound.TrimEnvToken(d.Provider))
	if d.Backend != "" && !session.KnownBackend(d.Backend) {
		return usageErrf("unknown backend in config.yaml")
	}
	if d.Host != "" {
		if _, err := backend.New("ssh", map[string]string{"host": d.Host}); err != nil {
			return usageErrf("invalid SSH host in config.yaml")
		}
	}
	if d.Provider != "" && !session.ValidProviderName(d.Provider) {
		return usageErrf("invalid provider name in config.yaml")
	}
	return nil
}

func (cfg sortieConfig) backendForContext(name string) backendDefaults {
	ctx := cfg.Contexts[name]
	return backendDefaults{
		Backend:  cmp.Or(ctx.Backend, cfg.Defaults.Backend),
		Host:     cmp.Or(ctx.Host, cfg.Defaults.Host),
		Provider: cmp.Or(ctx.Provider, cfg.Defaults.Provider),
	}
}

func applyRunConfig(f *runFlags) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	cfg, _, err := loadSortieConfig(path)
	if err != nil {
		return err
	}
	defaults := cfg.backendForContext(cfg.CurrentContext)
	envBackend := foldBackendName(textbound.TrimEnvToken(os.Getenv("SORTIE_BACKEND")))
	f.backend = cmp.Or(f.backend, envBackend, defaults.Backend, defaultBackend)
	switch f.backend {
	case "ssh":
		f.host = cmp.Or(f.host, textbound.TrimEnvToken(os.Getenv("SORTIE_HOST")), defaults.Host)
	case "provider":
		envProvider := foldBackendName(textbound.TrimEnvToken(os.Getenv("SORTIE_PROVIDER")))
		f.provider = cmp.Or(f.provider, envProvider, defaults.Provider)
	}
	return nil
}

func saveCurrentContext(path string, data []byte, name string) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return usageErrf("invalid config.yaml")
	}
	root := doc.Content[0] // A known context requires a mapping document.
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "current_context"}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
	found := false
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == key.Value {
			old := root.Content[i+1]
			old.Kind, old.Tag, old.Value = value.Kind, value.Tag, value.Value
			old.Alias, old.Content = nil, nil
			found = true
			break
		}
	}
	if !found {
		root.Content = append(root.Content, key, value)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("encode config.yaml: %w", err)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.yaml")
	if err != nil {
		return textbound.RedactFSErr(err)
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(buf.Bytes())
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err == nil {
		err = textbound.SyncDir(dir)
	}
	return textbound.RedactFSErr(err)
}
