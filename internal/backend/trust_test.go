package backend

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

func writeHomeFile(t *testing.T, rel, body string) string {
	t.Helper()
	p := filepath.Join(os.Getenv("HOME"), rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrustGrokFolderAppendsOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := writeHomeFile(t, ".grok/trusted_folders.toml", "")
	dir := "/some/repo"
	if err := trustGrokFolder(dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	text := string(b)
	if !strings.Contains(text, `[folders."/some/repo"]`) || !strings.Contains(text, "trusted = true") {
		t.Errorf("trusted folders = %q", text)
	}
	if err := trustGrokFolder(dir); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(path)
	if strings.Count(string(b2), dir) != 1 {
		t.Errorf("second trust appended again: %q", b2)
	}
	// missing file: created by append
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".grok"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := trustGrokFolder("/other"); err != nil {
		t.Fatalf("trust with no file: %v", err)
	}
	// Injected instant: decided_at is exactly the supplied time, byte-for-byte replayable.
	t.Setenv("HOME", t.TempDir())
	when := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	if err := trustGrokFolderAt("/sim/repo", when); err != nil {
		t.Fatal(err)
	}
	b3, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".grok/trusted_folders.toml"))
	want := "decided_at = " + strconv.FormatInt(when.Unix(), 10)
	if !strings.Contains(string(b3), want) {
		t.Errorf("injected trust = %q, want %q", b3, want)
	}
}

func TestTrustAgyWorkspace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	settings := map[string]any{"trustedWorkspaces": []any{"/existing"}, "other": "keep"}
	b, _ := json.Marshal(settings)
	path := writeHomeFile(t, ".gemini/antigravity-cli/settings.json", string(b))
	if err := trustAgyWorkspace("/new"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	list, _ := got["trustedWorkspaces"].([]any)
	if len(list) != 2 || list[0] != "/existing" || list[1] != "/new" || got["other"] != "keep" {
		t.Errorf("settings after trust = %v", got)
	}
	if err := trustAgyWorkspace("/new"); err != nil {
		t.Fatal(err)
	}
	out2, _ := os.ReadFile(path)
	var got2 map[string]any
	if err := json.Unmarshal(out2, &got2); err != nil {
		t.Fatal(err)
	}
	if list2, _ := got2["trustedWorkspaces"].([]any); len(list2) != 2 {
		t.Errorf("already-trusted appended again: %v", got2)
	}
	// corrupt settings and missing settings both fail, never silently proceed
	writeHomeFile(t, ".gemini/antigravity-cli/settings.json", "{bad")
	if err := trustAgyWorkspace("/x"); err == nil {
		t.Error("trustAgyWorkspace over corrupt settings succeeded")
	}
	t.Setenv("HOME", t.TempDir())
	if err := trustAgyWorkspace("/x"); err == nil {
		t.Error("trustAgyWorkspace with no settings file succeeded")
	}
}

func TestGrokToken(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := grokToken(); err == nil {
		t.Error("grokToken with no auth file succeeded")
	}
	writeHomeFile(t, ".grok/auth.json", `{"cursor::session":{"key":"sekret"}}`)
	if got, err := grokToken(); err != nil || got != "sekret" {
		t.Errorf("grokToken = %q, %v", got, err)
	}
	writeHomeFile(t, ".grok/auth.json", `{"other":{"key":"x"}}`)
	if _, err := grokToken(); err == nil || !strings.Contains(err.Error(), "grok login") {
		t.Errorf("grokToken without cursor key err = %v", err)
	}
	writeHomeFile(t, ".grok/auth.json", `{bad`)
	if _, err := grokToken(); err == nil || !strings.Contains(err.Error(), "parse") {
		t.Errorf("grokToken over corrupt auth err = %v, want parse context", err)
	}
	// A planted symlink at auth.json must not steer the credential read:
	// OpenNoFollowRegular refuses it, like the private-key and microagent
	// config reads. The wrapped cause is the open failure, never data.
	home := t.TempDir()
	t.Setenv("HOME", home)
	victim := filepath.Join(home, "victim.json")
	writeHomeFile(t, "victim.json", `{"cursor::session":{"key":"planted-target"}}`)
	if err := os.MkdirAll(filepath.Join(home, ".grok"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(home, ".grok", "auth.json")); err != nil {
		t.Fatal(err)
	}
	if got, err := grokToken(); err == nil || got != "" || !strings.Contains(err.Error(), "grok login") {
		t.Errorf("grokToken through symlink = %q, %v; want refused", got, err)
	}
}

func TestGrokStatusAndReleaseWithoutAgent(t *testing.T) {
	// No ~/.grok/auth.json -> rpc fails -> Status Unknown, but Release with no agent short-circuits.
	t.Setenv("HOME", t.TempDir())
	g := grok{}
	if got := g.Status(context.Background(), &session.Session{Agent: "abc"}); got != Unknown {
		t.Errorf("grok Status without login = %q, want unknown", got)
	}
	if err := g.Release(context.Background(), &session.Session{}); err != nil {
		t.Errorf("grok Release with no agent = %v, want nil", err)
	}
	if !g.Cloud() || g.Workdir() != "/workspace" {
		t.Errorf("grok cloud/workdir = %v/%q", g.Cloud(), g.Workdir())
	}
}

func TestAgyCloudWorkdirAndTmuxName(t *testing.T) {
	a := agy{}
	if !a.Cloud() || a.Workdir() != "~/.rvm/{id}/{repo}" {
		t.Errorf("agy cloud/workdir = %v/%q", a.Cloud(), a.Workdir())
	}
	if got := tmuxName(&session.Session{ID: "1207-150000"}); got != "rvm-1207-150000" {
		t.Errorf("tmuxName = %q", got)
	}
}

func TestSSHBackendProvisionRecordsAddr(t *testing.T) {
	b, err := New("ssh", map[string]string{"host": "me@box:2222"})
	if err != nil {
		t.Fatal(err)
	}
	s := &session.Session{}
	if err := b.Provision(context.Background(), s, Env{}); err != nil {
		t.Fatal(err)
	}
	if s.Transport != session.TransportSSH || s.Addr != "box:2222" || s.User != "me" {
		t.Errorf("ssh provision = %+v", s)
	}
	if b.Cloud() {
		t.Error("ssh backend reports Cloud")
	}
	if err := b.Release(context.Background(), s); err != nil {
		t.Errorf("ssh Release = %v", err)
	}
	if got := Workdir(b, &session.Session{ID: "1207-150000", Repo: "o/zos"}); got != "~/.rvm/1207-150000/zos" {
		t.Errorf("ssh Workdir = %q", got)
	}
	// grok workdir ignores id/repo
	gb, _ := New("grok", nil)
	if got := Workdir(gb, &session.Session{ID: "1207-150000", Repo: "o/zos"}); got != "/workspace" {
		t.Errorf("grok Workdir = %q", got)
	}
}
