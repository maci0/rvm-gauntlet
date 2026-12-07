package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

const (
	// agyWaitS is a 9-minute sleep, the longest single wait measured to work on Antigravity.
	agyWaitS = 540
	agyModel = "gemini-4-neon-low"
)

type agy struct{}

func init() {
	Register("agy", func(map[string]string) (Backend, error) { return agy{}, nil })
}

func (agy) Cloud() bool { return true }

// Workdir: Antigravity environments start without the repo; setup clones it here.
func (agy) Workdir() string { return SessionDir + "/{repo}" }

func (a agy) Provision(ctx context.Context, s *session.Session, env Env) error {
	err := provisionCloud(ctx, a, s, env, agyWaitS, a.launch)
	if err != nil && strings.Contains(err.Error(), "no tailcat address") {
		// seen 2026-12-07: "I can't start an SSH server or reverse tunnel (such as tailcat) to expose this VM"
		return fmt.Errorf("%w; Antigravity's agent has declined to start the SSH server before, check its reply in agy /resume", err)
	}
	return err
}

func tmuxName(s *session.Session) string { return "rvm-" + s.ID }

// agyLog is the CLI log of a session's agy, where refusals show reliably: the TUI redraws over its
// error lines, so the pane does not.
func agyLog(s *session.Session) string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "rvm-gauntlet", "agy", s.ID+".log")
}

// launch runs the agy TUI in a detached local tmux session: remote agents have no print or ACP mode
// ("--remote-agent does not support --print yet").
func (agy) launch(ctx context.Context, s *session.Session, prompt string) error {
	for _, bin := range []string{"agy", "tmux"} {
		if _, err := exec.LookPath(bin); err != nil {
			return fmt.Errorf("%s not found: %w", bin, err)
		}
	}
	if err := trustAgyWorkspace(s.Dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(agyLog(s)), 0o700); err != nil {
		return err
	}
	s.Agent = tmuxName(s)
	// argv form: tmux runs the command without a shell, so the prompt needs no quoting
	c := exec.CommandContext(ctx, "tmux", "new-session", "-d", "-s", s.Agent, "-c", s.Dir,
		"agy", "--remote-agent", "--model", agyModel, "--dangerously-skip-permissions",
		"--log-file", agyLog(s), "-i", prompt)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("tmux: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// trustAgyWorkspace adds dir to agy's trusted workspaces, so the CLI starts without a trust prompt.
func trustAgyWorkspace(dir string) error {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("agy settings: %w", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(b, &settings); err != nil {
		return fmt.Errorf("agy settings %s: %w", path, err)
	}
	list, _ := settings["trustedWorkspaces"].([]any)
	for _, d := range list {
		if d == dir {
			return nil
		}
	}
	settings["trustedWorkspaces"] = append(list, dir)
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".rvm-tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// tmux runs the local tmux CLI, which has no other interface.
func tmux(args ...string) ([]byte, error) { return exec.Command("tmux", args...).Output() }

func (agy) Status(_ context.Context, s *session.Session) Status {
	if _, err := tmux("has-session", "-t", "="+tmuxName(s)); err != nil {
		return Stopped
	}
	log, err := os.ReadFile(agyLog(s))
	switch {
	case err != nil:
		return Unknown
	case bytes.Contains(log, []byte("RESOURCE_EXHAUSTED")):
		return Refused // "Reached the limit of 15 running environments"
	case bytes.Contains(log, []byte("Failed to send message")):
		return Failed
	}
	return Running
}

// Release closes the local CLI. That does not end the remote turn: the agent ends it when it sees the
// release file, which rm writes, or by itself when nobody connected (orphanAfter).
func (agy) Release(_ context.Context, s *session.Session) error {
	if err := os.Remove(agyLog(s)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := tmux("has-session", "-t", "="+tmuxName(s)); err != nil {
		return nil
	}
	_, err := tmux("kill-session", "-t", "="+tmuxName(s))
	return err
}
