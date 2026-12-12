package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestServiceEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("detached TTL needs Unix")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "sortie.yaml")
	script := filepath.Join(dir, "init.sh")
	data := []byte("echo setup")
	if err := os.WriteFile(script, data, 0600); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`services:
  worker:
    profile: bench
    setup: [%q]
    lock: {%q: "%x"}
    healthcheck: {command: "test -f ready", interval: 3s}
    workdir: /tmp
    ttl: 2h
    restart: on-failure
`, script, script, sha256.Sum256(data))
	if err := os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	jobs, err := manifest(file)
	if err != nil {
		t.Fatal(err)
	}
	f := jobs[0].run
	if len(f.setup) != 1 || !bytes.Equal(f.setup[0], data) || f.check.Interval != 3*time.Second || f.ttl != 2*time.Hour || !f.supervise || f.workdir != "/tmp" {
		t.Fatal("lost service environment")
	}
	if err = os.WriteFile(script, []byte("echo edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manifest(file); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("changed dependency: %v", err)
	}
}

func TestSkillInstallPreservesEdits(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	a := App{Out: &out, json: true}
	args := []string{"install", dir}
	for _, changed := range []bool{true, false} {
		out.Reset()
		if err := a.installSkill(t.Context(), args); err != nil || !strings.Contains(out.String(), fmt.Sprintf(`"changed":%t`, changed)) {
			t.Fatalf("%s %v", out.String(), err)
		}
	}
	path := filepath.Join(dir, "sortie", "SKILL.md")
	if err := os.WriteFile(path, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.installSkill(t.Context(), args); err == nil {
		t.Fatal("overwrote edits")
	}
}

func TestSnapshotAndEvents(t *testing.T) {
	a, s, out := streamCmdFixture(t)
	s.Args = []string{"sensitive-argument"}
	if err := a.Store.SaveNew(s); err != nil {
		t.Fatal(err)
	}
	a.json = true
	if err := a.snapshot(t.Context(), []string{s.ID}); err != nil || strings.Contains(out.String(), "sensitive-argument") {
		t.Fatalf("snapshot: %v", err)
	}
	a.record(s, "started", nil)
	out.Reset()
	if err := a.history(t.Context(), []string{"--follow=false", s.ID}, true); err != nil || !strings.Contains(out.String(), `"action":"started"`) {
		t.Fatalf("events: %s %v", out.String(), err)
	}
}

func TestRunConnectAttempts(t *testing.T) {
	for _, value := range []string{"0", "21", "bogus", "2"} {
		f, err := parseRunFlags([]string{"--connect-attempts=" + value, "shell"})
		if value == "2" {
			if err != nil || f.connectAttempts != 2 {
				t.Fatalf("valid attempts: %v", err)
			}
		} else if err == nil {
			t.Errorf("accepted %q", value)
		}
	}
}
