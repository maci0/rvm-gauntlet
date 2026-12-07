package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/vm"
)

// Backend names from env or flag are configuration, and casing is not meaning:
// "SSH"/"Grok" must select the same backend (and pass the --rvm-host pairing
// check) instead of failing as an unknown backend or "host is for ssh, not SSH".
func TestBackendNameCaseInsensitive(t *testing.T) {
	t.Setenv("RVM_BACKEND", " SSH ")
	f, err := parseRunFlags(nil)
	if err != nil || f.backend != "ssh" {
		t.Errorf("env SSH: %+v, %v", f, err)
	}
	t.Setenv("RVM_BACKEND", "")
	f, err = parseRunFlags([]string{"--rvm-backend=GROK"})
	if err != nil || f.backend != "grok" {
		t.Errorf("flag GROK: %+v, %v", f, err)
	}
	f, err = parseRunFlags([]string{"--rvm-backend=SSH", "--rvm-host=box"})
	if err != nil || f.backend != "ssh" || f.host != "box" {
		t.Errorf("SSH+host: %+v, %v", f, err)
	}
}

// launchRepo is a clean, pushed github.com repo prepare() can check, chdir'd into.
func launchRepo(t *testing.T) {
	t.Helper()
	work := t.TempDir()
	origin := filepath.Join(work, "origin.git")
	git(t, work, "init", "-q", "--bare", "-b", "main", origin)
	local := filepath.Join(work, "local")
	git(t, work, "clone", "-q", origin, local)
	git(t, local, "commit", "-q", "--allow-empty", "-m", "base")
	git(t, local, "push", "-q", "-u", "origin", "main")
	git(t, local, "remote", "set-url", "origin", "git@github.com:o/repo.git")
	git(t, local, "config", "user.name", "t")
	git(t, local, "config", "user.email", "t@example.com")
	prev, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(prev) })
	if err := os.Chdir(local); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GH_TOKEN", "unused") // prepare must fail on the key before any token/network use
}

// prepare must refuse a backend whose SSH credential cannot work, before the
// release downloads (and, for cloud, before a VM is provisioned for it).
func TestPrepareValidatesSSHKey(t *testing.T) {
	launchRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")
	cfg := filepath.Join(home, "microagent.toml")
	if err := os.WriteFile(cfg, []byte("# cfg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MICROAGENT_CONFIG", cfg)

	// ssh backend, no key file and no agent: refused at prepare, nothing fetched.
	t.Setenv("RVM_SSH_KEY", filepath.Join(home, "missing-key"))
	t.Setenv("RVM_BACKEND", "")
	app := &App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(home, "state")}}
	f, err := parseRunFlags([]string{"--rvm-backend=ssh", "--rvm-host=box"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.prepare(context.Background(), f); err == nil || !strings.Contains(err.Error(), "no usable SSH key") {
		t.Errorf("prepare ssh without key = %v, want key refusal", err)
	}
	if strings.Contains(app.Err.(*bytes.Buffer).String(), "fetching latest") {
		t.Errorf("prepare fetched releases before the key check:\n%s", app.Err)
	}

	// Cloud backend: the key file is the only credential, so a missing private
	// key fails even before the .pub is read.
	f, err = parseRunFlags([]string{"--rvm-backend=grok"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.prepare(context.Background(), f); err == nil || !strings.Contains(err.Error(), "no usable SSH key file") {
		t.Errorf("prepare grok without key file = %v, want key-file refusal", err)
	}

	// Cloud backend with a valid private key but a mismatched sibling .pub:
	// the public half is derived from the private key, so prepare must NOT
	// refuse on the sibling file (a launch that read .pub here would boot a
	// VM no dial can authenticate to). Stop prepare hermetically at the
	// microagent-config check — the first check after derivation, before
	// any fetch — by pointing MICROAGENT_CONFIG at a missing file, and assert
	// the refusal is that check, never a key/.pub refusal.
	priv, _, err := newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(home, "id_ed25519")
	if err := os.WriteFile(keyPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	_, otherPub, err := newDeployKey("1207-150001")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath+".pub", []byte(otherPub+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RVM_SSH_KEY", keyPath)
	t.Setenv("MICROAGENT_CONFIG", filepath.Join(home, "missing-microagent.toml"))
	if _, err := app.prepare(context.Background(), f); err == nil ||
		!strings.Contains(err.Error(), "microagent config") ||
		strings.Contains(err.Error(), ".pub") || strings.Contains(err.Error(), "ssh-keygen") || strings.Contains(err.Error(), "no usable SSH key") {
		t.Errorf("prepare grok with mismatched .pub = %v, want refusal past key derivation (microagent config), not a .pub refusal", err)
	}
	// Missing sibling .pub entirely: same — derivation needs no .pub file.
	if err := os.Remove(keyPath + ".pub"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.prepare(context.Background(), f); err == nil || !strings.Contains(err.Error(), "microagent config") {
		t.Errorf("prepare grok with no .pub = %v, want refusal past key derivation", err)
	}
}

// doctor must apply each backend's own credential rule: for grok the key-file
// check (an agent does not count) and a public half derived from it, not mere
// existence of a sibling .pub (which prepare no longer reads at all).
func TestDoctorCloudKeyChecks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GH_TOKEN", "unused")
	t.Setenv("SSH_AUTH_SOCK", "/nonexistent/sock")
	out := &bytes.Buffer{}
	app := &App{Out: out, Err: &bytes.Buffer{}, Store: session.Store{Dir: filepath.Join(home, "state")}}

	t.Setenv("RVM_SSH_KEY", filepath.Join(home, "missing"))
	_ = app.doctor(context.Background(), []string{"--rvm-backend=grok"}) // exitCode(1) expected; output is the assertion
	if !strings.Contains(out.String(), "an ssh-agent is not enough") {
		t.Errorf("doctor grok missing key line lacks cloud guidance:\n%s", out)
	}

	priv, _, err := newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(home, "id_ed25519")
	if err := os.WriteFile(keyPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	// No sibling .pub at all: derived public half passes, nothing FAILs on it.
	t.Setenv("RVM_SSH_KEY", keyPath)
	out.Reset()
	_ = app.doctor(context.Background(), []string{"--rvm-backend=grok"})
	if strings.Contains(out.String(), "FAIL  public key") || strings.Contains(out.String(), "FAIL  SSH key") {
		t.Errorf("doctor grok valid private key (no .pub) reported FAIL:\n%s", out)
	}
	if !strings.Contains(out.String(), "ok    public key (derived from") {
		t.Errorf("doctor grok lacks derived public-key ok line:\n%s", out)
	}
	// Mismatched sibling .pub: warn line (never FAIL), collapsed path, no full-path leak.
	_, otherPub, err := newDeployKey("1207-150001")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath+".pub", []byte(otherPub+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	_ = app.doctor(context.Background(), []string{"--rvm-backend=grok"})
	if !strings.Contains(out.String(), "warn  public key ~/id_ed25519.pub") || strings.Contains(out.String(), "FAIL  public key") {
		t.Errorf("doctor grok mismatched .pub not a collapsed warn:\n%s", out)
	}
	if strings.Contains(out.String(), "public key "+keyPath) || strings.Contains(out.String(), "ssh-keygen -y -f "+keyPath) {
		t.Errorf("doctor leaked full key path:\n%s", out)
	}
	_ = vm.KeyPath
}
