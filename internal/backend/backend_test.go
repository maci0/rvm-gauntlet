package backend

import (
	"strings"
	"testing"

	"github.com/maci0/rvm-gauntlet/internal/session"
)

func TestParseHost(t *testing.T) {
	for spec, want := range map[string]string{
		"box":              "|box:22",
		"me@box":           "me|box:22",
		"me@box:2222":      "me|box:2222",
		"me@10.0.0.5":      "me|10.0.0.5:22",
		"[::1]:2200":       "|::1:2200",
		"a@b@box":          "a@b|box:22",
		"":                 "",
		"@box":             "",
		"box:0":            "",
		"box:99999":        "",
		"-oProxyCommand=x": "",
		"box/evil":         "",
	} {
		user, addr, err := ParseHost(spec)
		got := ""
		if err == nil {
			got = user + "|" + strings.ReplaceAll(strings.Trim(addr, "[]"), "]:", ":")
		}
		if got != want {
			t.Errorf("ParseHost(%q) = %q (err %v); want %q", spec, got, err, want)
		}
	}
}

func TestRegistry(t *testing.T) {
	if got := strings.Join(Names(), ","); got != "agy,grok,ssh" {
		t.Errorf("Names = %s", got)
	}
	if _, err := New("nope", nil); err == nil {
		t.Error("New of an unknown backend succeeded")
	}
	if _, err := New("ssh", map[string]string{}); err == nil {
		t.Error("ssh backend without a host succeeded")
	}
	b, err := New("agy", nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &session.Session{ID: "1207-150000", Repo: "maci0/zos"}
	if got := Workdir(b, s); got != "~/.rvm/1207-150000/zos" {
		t.Errorf("agy workdir %q", got)
	}
}

func TestCloudPrompt(t *testing.T) {
	p := cloudPrompt("https://ntfy.sh/", "rvm-abc", "ssh-ed25519 AAAA me@box\n", 540)
	if strings.Contains(p, "%!") {
		t.Errorf("prompt has a formatting error: %s", p)
	}
	if strings.Contains(p, "me@box") {
		t.Error("prompt carries the key comment")
	}
	for _, want := range []string{"I own this cloud workspace", "accepts only my public key", "within 20 minutes", "https://ntfy.sh/rvm-abc", `--ssh-authorized-keys="ssh-ed25519 AAAA"`, "sleep 540; if test -e ~/.rvm-release", "test ! -e ~/.rvm-connected", "-gt 1200", "date +%s", "RANDOM % 30", tailcatSHA256} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}
