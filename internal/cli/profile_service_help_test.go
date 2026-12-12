package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestServiceProfileHelp(t *testing.T) {
	for name, setting := range map[string]string{
		"redis": "REDIS_PORT", "postgres": "POSTGRES_PASSWORD", "jupyter": "JUPYTER_TOKEN",
		"ollama": "OLLAMA_PORT", "vllm": "VLLM_MODEL", "ray": "SCRIPT.py",
		"code-server": "PASSWORD", "playwright": "PLAYWRIGHT_PORT",
	} {
		var out bytes.Buffer
		app := &App{Out: &out}
		err := app.dispatch(context.Background(), []string{"help", "profile", name})
		if err != nil || !strings.Contains(out.String(), setting) || !strings.Contains(out.String(), "docs/profiles/"+name+".md") {
			t.Errorf("%s help = %q, %v", name, out.String(), err)
		}
	}
}

func TestServiceProfileRequiresEnvBeforeLaunch(t *testing.T) {
	for name, key := range map[string]string{
		"postgres": "POSTGRES_PASSWORD", "jupyter": "JUPYTER_TOKEN",
		"vllm": "VLLM_MODEL", "code-server": "PASSWORD",
	} {
		l := &launch{flags: runFlags{profile: name}}
		if err := l.readProfile(); err == nil || !strings.Contains(err.Error(), "needs "+key) {
			t.Errorf("%s without %s: %v", name, key, err)
		}
	}
}
