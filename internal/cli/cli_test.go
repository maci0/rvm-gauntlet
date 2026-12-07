package cli

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestParseRunFlags(t *testing.T) {
	t.Setenv("RVM_BACKEND", "")
	f, err := parseRunFlags([]string{"-j", "10", "--rvm-backend", "ssh", "--rvm-host=me@box", "--push", "--rvm-detach", "--rvm-keep"})
	if err != nil {
		t.Fatal(err)
	}
	if f.backend != "ssh" || f.host != "me@box" || !f.detach || !f.keep || strings.Join(f.gauntlet, " ") != "-j 10 --push" {
		t.Errorf("parsed %+v", f)
	}
	f, err = parseRunFlags([]string{"--rvm-detach", "--", "-r", "project", "--rvm-keep"})
	if err != nil || !f.detach || f.keep || strings.Join(f.gauntlet, " ") != "-r project --rvm-keep" {
		t.Errorf("after --: %+v, %v", f, err)
	}
	if f, _ := parseRunFlags(nil); f.backend != defaultBackend {
		t.Errorf("default backend %q", f.backend)
	}
	t.Setenv("RVM_BACKEND", "agy")
	if f, _ := parseRunFlags(nil); f.backend != "agy" {
		t.Errorf("RVM_BACKEND ignored: %q", f.backend)
	}
	t.Setenv("RVM_BACKEND", " agy ")
	if f, _ := parseRunFlags(nil); f.backend != "agy" {
		t.Errorf("padded RVM_BACKEND not trimmed: %q", f.backend)
	}
	// An explicit empty value is a mistake, not "use the default".
	for _, bad := range [][]string{
		{"--rvm-bogus"}, {"--rvm-backend"}, {"--rvm-detach=yes"}, {"--rvm-host=box"}, // host needs ssh
		{"--rvm-backend="}, {"--rvm-backend", " "}, {"--rvm-host="},
	} {
		if _, err := parseRunFlags(bad); err == nil {
			t.Errorf("parseRunFlags(%q) succeeded", bad)
		}
	}
}

func TestNewDeployKey(t *testing.T) {
	priv, pub, err := newDeployKey("1207-150000")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(priv), "-----BEGIN OPENSSH PRIVATE KEY-----") || !strings.HasPrefix(pub, "ssh-ed25519 ") {
		t.Errorf("key pair %q / %q", priv[:40], pub)
	}
}

func TestExtraArgsRejected(t *testing.T) {
	app := &App{Out: io.Discard, Err: io.Discard}
	for _, args := range [][]string{
		{"wait", "--interval", "10ms", "id1", "id2"},
		{"rm", "id1", "id2"},
		{"ls", "id1"},
		{"version", "extra"},
		{"help", "extra"},
		{"update", "--check", "extra"},
	} {
		if err := app.dispatch(context.Background(), args); err == nil {
			t.Errorf("dispatch %q succeeded; want a rejection", args)
		}
	}
}
