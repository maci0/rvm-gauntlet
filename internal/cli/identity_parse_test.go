package cli

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/gitrepo"
)

func TestParseGitIdentity(t *testing.T) {
	tests := []struct {
		name, email, cfg string
	}{
		{"Jane Doe", "j@example.com", "user.name\nJane Doe\x00user.email\nj@example.com\x00"},
		// Newline in value must survive whole (was truncated at line break).
		{"a\nb-injected", "e@example.com", "user.name\na\nb-injected\x00user.email\ne@example.com\x00"},
		{"\nlead", "e@example.com", "user.name\n\nlead\x00user.email\ne@example.com\x00"},
		{"trail\n", "e@example.com", "user.name\ntrail\n\x00user.email\ne@example.com\x00"},
		{"  leadspace", "e@example.com", "user.name\n  leadspace\x00user.email\ne@example.com\x00"},
		// Last scope wins (git lists system, global, local).
		{"local", "l@example.com", "user.name\nglobal\x00user.name\nlocal\x00user.email\ng@example.com\x00user.email\nl@example.com\x00"},
		// Valueless key (bare, no newline) is skipped, not taken as "".
		{"", "e@example.com", "user.name\x00user.email\ne@example.com\x00"},
		{"", "", "user.name\x00"},
		{"", "", ""},
		{"", "", "garbage\x00"},
	}
	for _, tc := range tests {
		gotName, gotEmail := parseGitIdentity(tc.cfg)
		if gotName != tc.name || gotEmail != tc.email {
			t.Errorf("parseGitIdentity(%q) = (%q, %q), want (%q, %q)", tc.cfg, gotName, gotEmail, tc.name, tc.email)
		}
	}
}

// End-to-end: the -z listing prepare() runs must round-trip a
// newline-bearing user.name through a real git.
func TestGitIdentityRoundTripNewline(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		c := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "user.name", "a\nb-injected")
	run("config", "user.email", "e@example.com")
	cfg, err := gitrepo.GitCtx(context.Background(), "-C", dir, "config", "--get-regexp", "-z", `^user\.(name|email)$`)
	if err != nil {
		t.Fatal(err)
	}
	name, email := parseGitIdentity(cfg)
	if name != "a\nb-injected" || email != "e@example.com" {
		t.Fatalf("identity = (%q, %q), want (%q, %q); raw %q", name, email, "a\nb-injected", "e@example.com", cfg)
	}
	if strings.Contains(cfg, "\x00") == false {
		t.Fatalf("expected NUL framing in %q", cfg)
	}
}

// A failed identity read (ctx done, git missing) must not masquerade as
// "user.name is not set": only git's exit-1 no-match is an absence.
func TestGitConfigNoMatch(t *testing.T) {
	for _, tc := range []struct {
		code int
		want bool
	}{
		{1, true},
		{128, false},
	} {
		err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", tc.code)).Run()
		if got := gitConfigNoMatch(err); got != tc.want {
			t.Errorf("gitConfigNoMatch(exit %d) = %v, want %v", tc.code, got, tc.want)
		}
		if got := gitConfigNoMatch(fmt.Errorf("read git identity: %w", err)); got != tc.want {
			t.Errorf("gitConfigNoMatch(wrapped exit %d) = %v, want %v", tc.code, got, tc.want)
		}
	}
	if gitConfigNoMatch(context.Canceled) || gitConfigNoMatch(errors.New("boom")) || gitConfigNoMatch(nil) {
		t.Error("gitConfigNoMatch(non-exit error) = true, want false")
	}
}

// Both keys unset in a real repo: the --get-regexp read fails exit-1, so
// prepare lands on the named missing-key error, not "read git identity".
func TestGitIdentityUnsetRepo(t *testing.T) {
	dir := t.TempDir()
	c := exec.Command("git", "-C", dir, "init", "-q")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	_, err := gitrepo.GitCtx(context.Background(), "-C", dir, "config", "--get-regexp", "-z", `^user\.(name|email)$`)
	if err == nil || !gitConfigNoMatch(err) {
		t.Fatalf("unset identity read = %v, want exit-1 no-match", err)
	}
}
