package backend

import (
	"strings"
	"testing"

	"github.com/maci0/sortie/internal/session"
)

func TestParseHost(t *testing.T) {
	t.Parallel()
	for spec, want := range map[string]string{
		"box":                 "|box:22",
		"me@box":              "me|box:22",
		"me@box:2222":         "me|box:2222",
		"me@10.0.0.5":         "me|10.0.0.5:22",
		"[::1]:2200":          "|::1:2200",
		"EXAMPLE.com":         "|example.com:22",
		"Me@EXAMPLE.com:2222": "Me|example.com:2222",
		"example.com.":        "|example.com:22",
		"[FE80::1]:22":        "|fe80::1:22",
		"a@b@box":             "", // '@' in user part: rejected here; session.validate also rejects it, so accepting here would strand the session at Load (see host_roundtrip_test.go)
		"":                    "",
		"@box":                "",
		"box:0":               "",
		"box:99999":           "",
		"-oProxyCommand=x":    "",
		"box/evil":            "",
		"box:ssh":             "",
		"box:22:extra":        "",
		"::1":                 "",
		"::not-an-ip":         "",
		"-u@box":              "",
		"u s@box":             "",
		"box\n-evil":          "",
		"[notanip]:22":        "",
	} {
		user, addr, err := parseHost(spec)
		got := ""
		if err == nil {
			got = user + "|" + strings.ReplaceAll(strings.Trim(addr, "[]"), "]:", ":")
		}
		if got != want {
			t.Errorf("parseHost(%q) = %q (err %v); want %q", spec, got, err, want)
		}
	}
}

func TestRegistry(t *testing.T) {
	t.Parallel()
	if got := strings.Join(Names(), ","); got != "agy,grok,ssh" {
		t.Errorf("Names = %s", got)
	}
	// session.Load rejects files naming backends this build lacks; the two
	// lists must agree (session cannot import backend, it is imported by it).
	st := session.Store{Dir: t.TempDir()}
	for _, n := range Names() {
		if err := st.Save(&session.Session{ID: "0101-000000", Backend: n}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Load("0101-000000"); err != nil {
			t.Errorf("session.Load rejects registered backend %q: %v", n, err)
		}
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
	if got := Workdir(b, s); got != "~/.sortie/1207-150000/zos" {
		t.Errorf("agy workdir %q", got)
	}
}

func TestCloudPrompt(t *testing.T) {
	t.Parallel()
	// Structurally valid blob (type string + key material); content need
	// not parse as a real key for the prompt-shape assertion.
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me"
	p, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", key+"\n", 540, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", `ssh-ed25519 AAAA"; rm -rf ~; echo "x`, 540, "", false); err == nil {
		t.Error("cloud prompt accepted a key with shell metacharacters")
	}
	// Comment ("me", usually user@host) stays out of the prompt sent to the cloud agent.
	// SHA-256 capability probe, not GNU name alone: a cloud VM image
	// without coreutils has shasum but no sha256sum (BSD/BusyBox-minimal),
	// and a bare `sha256sum -c` would exit 127 before tailcat ever starts.
	// Same probe setup.sh and vm.sha256Cmd already use.
	for _, want := range []string{
		"I own this cloud workspace", "accepts only my public key", "within 20 minutes",
		"https://ntfy.sh/sortie-abc", `--ssh-authorized-keys="` + strings.Join(strings.Fields(key)[:2], " ") + `"`,
		"sleep 540; tc_mtime()", "if test -e ~/.sortie-release", "test ! -e ~/.sortie-connected", "-gt 1200", "date +%s",
		// mtime probe is capability-split, not GNU-only: `stat -c %Y` fails on
		// BSD/macOS/BusyBox stat, which would break the orphan-release check
		// there (empty substitution -> arithmetic syntax error, never RELEASE).
		"stat -c %Y", "stat -f %m", "tc_mtime /tmp/tc.log",
		tailcatSHA256, "command -v sha256sum", "shasum -a 256 -c -",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(p, key) {
		t.Error("prompt leaks the public key comment")
	}
	// Step 1 must fail loudly when tailcat never started (a dead server +
	// 8 failed posts must not exit 0 and keep the turn open for 10 minutes),
	// and must not share fixed /tmp paths with a racing retry.
	// No seq/RANDOM: the agent's shell may be dash (pre-POSIX, no RANDOM)
	// and a musl-minimal VM may lack seq; a while counter + attempt-scaled
	// sleep need neither.
	for _, bad := range []string{"seq 30", "RANDOM"} {
		if strings.Contains(p, bad) {
			t.Errorf("prompt uses non-portable %q:\n%s", bad, p)
		}
	}
	for _, want := range []string{"mktemp -d", `while [ $i -lt 30 ]`, "Only if step 1 succeeded"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "/tmp/tc.tgz") || strings.Contains(p, "/tmp/tc.log ") {
		t.Errorf("prompt uses fixed /tmp paths a racing retry can clobber:\n%s", p)
	}
}

func TestCloudPromptRejectsInjectedBaseAndTopic(t *testing.T) {
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me"
	for _, base := range []string{
		"https://ntfy.sh/; rm -rf ~ #",
		"https://ntfy.sh/$(touch pwned)/",
		"https://ntfy.sh/ x",
		"http://ntfy.sh/",
		"https://user@ntfy.sh/",
		"https://ntfy.sh/?x=1",
		"",
	} {
		if _, err := cloudPrompt(base, "sortie-abc", key, 540, "", false); err == nil {
			t.Errorf("cloudPrompt base %q succeeded, want error", base)
		}
	}
	for _, topic := range []string{"sortie-abc; rm -rf ~", "sortie-a/b", "sortie-a?x=1", "evil", "sortie-a b", ""} {
		if _, err := cloudPrompt("https://ntfy.sh/", topic, key, 540, "", false); err == nil {
			t.Errorf("cloudPrompt topic %q succeeded, want error", topic)
		}
	}
	if _, err := cloudPrompt("http://127.0.0.1:1234/", "sortie-abc", key, 540, "", false); err != nil {
		t.Errorf("cloudPrompt loopback http base rejected: %v", err)
	}
}

func TestValidatePubKey(t *testing.T) {
	t.Parallel()
	good := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me@host"
	key, err := ValidatePubKey(good, "/k/id_ed25519")
	if err != nil {
		t.Fatal(err)
	}
	if key != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=" {
		t.Errorf("ValidatePubKey = %q, want type+blob only", key)
	}
	// A UTF-8 BOM (Windows editor) is an encoding declaration, not key
	// material: the same key must validate with it stripped.
	if bomKey, err := ValidatePubKey("\ufeff"+good, "/k/id_ed25519"); err != nil || bomKey != key {
		t.Errorf("ValidatePubKey(BOM) = %q, %v; want same key", bomKey, err)
	}
	// Invalid UTF-8 bytes (even in the discarded comment) are not a key
	// ssh-keygen wrote.
	if _, err := ValidatePubKey(good+" bad\xffcomment", "/k/id_ed25519"); err == nil {
		t.Error("ValidatePubKey accepted invalid-UTF8 comment")
	}
	// The launch-time failure must name the key path it came from (prepare rejects
	// a garbage .pub before provisioning, with a regenerable hint), collapsed:
	// doctor/launch errors are shareable text and must not leak the home path.
	for _, bad := range []string{"not-a-key", "", "ssh-ed25519 AAAA\"; touch pwned"} {
		if _, err := ValidatePubKey(bad, "/k/id_ed25519"); err == nil ||
			!strings.Contains(err.Error(), "k/id_ed25519") || !strings.Contains(err.Error(), "ssh-keygen") ||
			strings.Contains(err.Error(), "public key /k/") {
			t.Errorf("ValidatePubKey(%q) err = %v, want collapsed path + ssh-keygen hint", bad, err)
		}
	}
}

func TestCloudPromptRejectsInjectedPubkey(t *testing.T) {
	for _, bad := range []string{
		"ssh-ed25519 AAAA $(touch pwned)",
		"ssh-ed25519 AAAA\nmalicious second line",
		"ssh-ed25519 AAAA\"; touch pwned",
		"not-a-key",
	} {
		if _, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", bad, 540, "", false); err == nil {
			t.Errorf("cloudPrompt(%q) succeeded, want error", bad)
		}
	}
}

// TestCloudPromptInstallAndMessage: step 2 asks for the repo's dependencies and
// the ready file; a --message lands in step 2, before the ready file and
// the hold loop, so the agent acts on it before holding.
func TestCloudPromptInstallAndMessage(t *testing.T) {
	t.Parallel()
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	plain, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", key, 540, "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2. Then, only if step 1 succeeded", "language toolchains", "~/.profile", "to ~/.sortie-ready", "3. Then keep this turn open"} {
		if !strings.Contains(plain, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(plain, "which I added for this run") {
		t.Error("prompt without a message has the message header")
	}
	msg := "Also install wine64.\nUse Python 3.12."
	p, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", key, 540, msg, false)
	if err != nil {
		t.Fatal(err)
	}
	at, ready, hold := strings.Index(p, msg), strings.Index(p, "to ~/.sortie-ready"), strings.Index(p, "3. Then keep")
	if at < 0 || at > ready || ready > hold {
		t.Errorf("message at %d, ready file at %d, hold loop at %d: want message < ready < hold", at, ready, hold)
	}
	vm, err := cloudPrompt("https://ntfy.sh/", "sortie-abc", key, 540, msg, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(vm, "general-purpose VM") || !strings.Contains(vm, msg) ||
		!strings.Contains(vm, ReleaseFile) || strings.Contains(vm, ReadyFile) ||
		strings.Contains(vm, "language toolchains") {
		t.Fatalf("unexpected VM-only prompt: %s", vm)
	}
}

func TestValidateMessage(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"install wine", "line one\nline two\tindented", "über ✓"} {
		if err := ValidateMessage(ok); err != nil {
			t.Errorf("ValidateMessage(%q) = %v", ok, err)
		}
	}
	// Loopback http bases fold the hostname (net/url lowercases the
	// scheme only): LOCALHOST is loopback, the Kelvin-sign spelling
	// must not alias onto it under a Unicode fold.
	for _, okBase := range []string{"http://LOCALHOST:8080/", "http://LocalHost/"} {
		if err := validPromptBase(okBase); err != nil {
			t.Errorf("validPromptBase(%q) = %v, want loopback accepted", okBase, err)
		}
	}
	if err := validPromptBase("http://\u212aocalhost/"); err == nil {
		t.Error("validPromptBase accepted Kelvin-sign loopback alias")
	}
	for _, bad := range []string{"a\x1b[31mred", "nul\x00", "cr\r", "\xff", strings.Repeat("x", MaxMessage+1)} {
		if err := ValidateMessage(bad); err == nil {
			t.Errorf("ValidateMessage(%.20q) accepted", bad)
		}
	}
}
