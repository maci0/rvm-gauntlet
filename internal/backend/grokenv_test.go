//go:build unix

package backend

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maci0/sortie/internal/ntfy"
	"github.com/maci0/sortie/internal/session"
)

func TestWithBootTerminal(t *testing.T) {
	terminals := func(t *testing.T, envJSON string) []map[string]string {
		t.Helper()
		var obj struct {
			Terminals []map[string]string `json:"terminals"`
		}
		if err := json.Unmarshal([]byte(envJSON), &obj); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, envJSON)
		}
		return obj.Terminals
	}
	for _, original := range []string{"", "{}", "null"} {
		got, err := withBootTerminal(original, "run-me")
		if err != nil {
			t.Fatalf("%q: %v", original, err)
		}
		if ts := terminals(t, got); len(ts) != 1 || ts[0]["name"] != bootTerminal || ts[0]["command"] != "run-me" {
			t.Errorf("%q: terminals = %v", original, ts)
		}
		if !strings.Contains(got, `"start": "true # sortie"`) {
			t.Errorf("%q: no start command, so grok would not run the terminal:\n%s", original, got)
		}
	}

	// The user's own keys and terminals survive; a stale boot terminal is replaced, not duplicated.
	user := `{"install":"make deps","terminals":[{"name":"db","command":"pg_ctl start"},{"name":"` + bootTerminal + `","command":"old"}]}`
	got, err := withBootTerminal(user, "new")
	if err != nil {
		t.Fatal(err)
	}
	userStart, err := withBootTerminal(`{"start":"make up"}`, "new")
	if err != nil || !strings.Contains(userStart, `"start": "make up"`) {
		t.Errorf("user start replaced: %v\n%s", err, userStart)
	}
	if !strings.Contains(got, `"install": "make deps"`) {
		t.Errorf("install key lost:\n%s", got)
	}
	ts := terminals(t, got)
	if len(ts) != 2 || ts[0]["name"] != "db" || ts[1]["name"] != bootTerminal || ts[1]["command"] != "new" {
		t.Errorf("terminals = %v, want db then the new boot terminal", ts)
	}

	// Removing it leaves an explicit empty list: grok env deploy ignores {}.
	got, err = withBootTerminal(`{"terminals":[{"name":"`+bootTerminal+`","command":"old"}]}`, "")
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(got, `{"terminals":[]}`) {
		t.Errorf("removed = %s, want {\"terminals\":[]}", got)
	}

	// A crashed launch's leftovers (its start and terminal) both go; the user's start stays.
	left, _ := withBootTerminal(`{"start":"`+bootStart+`","terminals":[{"name":"`+bootTerminal+`","command":"old"}]}`, "")
	if !sameJSON(left, `{"terminals":[]}`) {
		t.Errorf("crash leftovers not removed: %s", left)
	}
	if kept, _ := withBootTerminal(`{"start":"make up"}`, ""); !sameJSON(kept, `{"start":"make up","terminals":[]}`) {
		t.Errorf("user start removed: %s", kept)
	}

	for _, bad := range []string{"[1]", `{"terminals":"x"}`, "{"} {
		if _, err := withBootTerminal(bad, "x"); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// fakeGrok serves the environment RPCs from envJSON (ignoring, like Grok, any write whose text it
// has held before) and puts a grok for agent creation. The log keeps the order of environment
// writes and starts.
func fakeGrok(t *testing.T, envJSON string) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	logf := func(entry string) {
		f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		fmt.Fprintf(f, "--- %s\n", entry)
	}
	var mu sync.Mutex
	seen := map[string]bool{envJSON: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		logf("rpc " + r.URL.Path)
		switch {
		case strings.HasSuffix(r.URL.Path, "/"+grokStartMethod):
			logf("start agent")
			if got := r.Header.Get("Content-Type"); got != "application/proto" {
				t.Errorf("start Content-Type = %q", got)
			}
			_, _ = w.Write(appendProtoBytes(nil, 1, appendProtoBytes(nil, 1, []byte("bc-test"))))
		case strings.HasSuffix(r.URL.Path, "/SetPersonalEnvironmentJson"):
			logf("set " + body["environmentJson"])
			if !seen[body["environmentJson"]] {
				envJSON = body["environmentJson"]
				seen[envJSON] = true
			}
			fmt.Fprint(w, `{}`)
		case strings.HasSuffix(r.URL.Path, "/GetPersonalEnvironmentJson"):
			_ = json.NewEncoder(w).Encode(map[string]string{"environmentJson": envJSON, "repoUrl": body["repoUrl"]})
		default:
			fmt.Fprint(w, `{"composer":{"composer":{"status":"BACKGROUND_COMPOSER_STATUS_RUNNING"}}}`)
		}
	}))
	t.Cleanup(srv.Close)
	stubRPC(t, srv)

	t.Setenv("HOME", t.TempDir())
	return log
}

// provisionNoAddress runs grok Provision against an ntfy server that never reports an address.
func provisionNoAddress(t *testing.T, s *session.Session, boot bool) (Env, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)
	old := AddressTimeout
	AddressTimeout = 20 * time.Millisecond
	t.Cleanup(func() { AddressTimeout = old })
	env := Env{PubKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= me",
		Log: &bytes.Buffer{}, BootTailcat: func() bool { return boot },
		Rendezvous: NtfyRendezvous{&ntfy.Client{Base: srv.URL + "/", HTTP: srv.Client(), PollEvery: time.Millisecond}}}
	return env, (grok{}).Provision(context.Background(), s, env)
}

// Provision with BootTailcat writes the boot terminal before launching the agent and restores the
// user's environment afterwards, here after the address wait timed out.
func TestGrokProvisionBootsAndRestoresEnvironment(t *testing.T) {
	log := fakeGrok(t, `{"install":"make deps"}`)
	s := &session.Session{ID: "20261208-010203", Backend: "grok", Repo: "o/r", Dir: t.TempDir()}
	env, err := provisionNoAddress(t, s, true)
	if err == nil {
		t.Fatal("Provision succeeded without an address")
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	allSteps := strings.Split(strings.TrimSuffix(strings.TrimPrefix(string(b), "--- "), "\n"), "\n--- ")
	// Both deploy callers hold the value they read under the per-repo
	// lock, so a deploy must not re-read it: exactly one environment Get
	// precedes each Set (caller read + write readback), never a second
	// between a caller's read and its write. Address-wait alive polls
	// (GetBackgroundComposerInfo) share the log and count for neither.
	{
		gets := 0
		for _, step := range allSteps {
			if strings.HasPrefix(step, "rpc /GetPersonalEnvironmentJson") {
				gets++
			}
		}
		if gets != 4 {
			t.Fatalf("steps carry %d environment reads, want 4 (caller read + readback per deploy):\n%s", gets, b)
		}
	}
	var steps []string
	for _, step := range allSteps {
		if strings.HasPrefix(step, "set ") || step == "start agent" {
			steps = append(steps, step)
		}
	}
	if len(steps) != 3 || !strings.HasPrefix(steps[0], "set ") || steps[1] != "start agent" || !strings.HasPrefix(steps[2], "set ") {
		t.Fatalf("steps = %q, want set, start agent, set", steps)
	}
	var boot struct {
		Install   string              `json:"install"`
		Start     string              `json:"start"`
		Terminals []map[string]string `json:"terminals"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(steps[0], "set ")), &boot); err != nil {
		t.Fatal(err)
	}
	if boot.Install != "make deps" || boot.Start == "" || len(boot.Terminals) != 1 || boot.Terminals[0]["name"] != bootTerminal {
		t.Fatalf("boot environment lacks the user's keys, a start command or the terminal: %+v", boot)
	}
	// Grok expands the command once before running it: nothing in it may be expandable.
	cmd := boot.Terminals[0]["command"]
	if strings.ContainsAny(cmd, "$`\"'\\") {
		t.Errorf("terminal command has shell-expandable characters: %s", cmd)
	}
	// The terminal writes the hold script, then runs the tailcat block.
	hold, rest, ok1 := strings.Cut(strings.TrimPrefix(cmd, "echo "), " | base64 -d > "+holdPath(s.Topic)+" && echo ")
	enc, ok2 := strings.CutSuffix(rest, " | base64 -d | bash")
	holdText, err1 := base64.StdEncoding.DecodeString(hold)
	block, err2 := base64.StdEncoding.DecodeString(enc)
	want, _ := tailcatBlock(env.Rendezvous, s.Topic, env.PubKey)
	if !ok1 || !ok2 || err1 != nil || err2 != nil || string(holdText) != holdScript(s.Topic) || string(block) != want {
		t.Errorf("terminal command does not decode to this session's hold script and tailcat block: %s", cmd)
	}
	if restored := strings.TrimPrefix(steps[2], "set "); !sameJSON(restored, `{"install":"make deps","terminals":[]}`) {
		t.Errorf("restored %q, want the user's keys and no boot terminal", restored)
	}
}

// Without BootTailcat the environment is not touched.
func TestGrokProvisionWithoutBootLeavesEnvironment(t *testing.T) {
	log := fakeGrok(t, "{}")
	s := &session.Session{ID: "20261208-010204", Backend: "grok", Repo: "o/r", Dir: t.TempDir()}
	_, _ = provisionNoAddress(t, s, false)
	b, _ := os.ReadFile(log)
	if strings.Contains(string(b), "set ") {
		t.Errorf("environment written without BootTailcat:\n%s", b)
	}
}

func TestGrokProvisionRestoresEveryLaunch(t *testing.T) {
	fakeGrok(t, `{"install":"make deps"}`)
	for i, id := range []string{"20261208-010206", "20261208-010207"} {
		s := &session.Session{ID: id, Backend: "grok", Repo: "o/r", Dir: t.TempDir()}
		env, _ := provisionNoAddress(t, s, true)
		if w := env.Log.(*bytes.Buffer).String(); strings.Contains(w, "warning") {
			t.Errorf("launch %d: %s", i+1, w)
		}
		got, err := grokEnvJSON(context.Background(), "github.com/o/r")
		if err != nil || !sameJSON(got, `{"install":"make deps","terminals":[]}`) {
			t.Errorf("launch %d left %q (%v)", i+1, got, err)
		}
	}
}

// A launch that may not boot tailcat (a peer launch for the repo is still
// waiting) must strip the peer's boot terminal before its agent starts,
// else its VM runs the peer's block and posts this VM's address to the
// peer's topic. The peer's agent still starts tailcat.
func TestGrokProvisionStripsPeerBootTerminal(t *testing.T) {
	peer, _ := withBootTerminal(`{"install":"make deps"}`, "echo cGVlcg== | base64 -d | bash")
	log := fakeGrok(t, peer)
	s := &session.Session{ID: "20261208-010205", Backend: "grok", Repo: "o/r", Dir: t.TempDir()}
	_, _ = provisionNoAddress(t, s, false)
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for step := range strings.SplitSeq(string(b), "\n--- ") {
		step = strings.TrimPrefix(step, "--- ")
		if strings.HasPrefix(step, "set ") || strings.HasPrefix(step, "start agent") {
			steps = append(steps, strings.TrimSpace(step))
		}
	}
	if len(steps) < 2 || !strings.HasPrefix(steps[0], "set ") || steps[1] != "start agent" {
		t.Fatalf("steps = %q, want the environment set before the agent starts", steps)
	}
	if got := strings.TrimPrefix(steps[0], "set "); bootEnvCommand(got) != "" || !sameJSON(got, `{"install":"make deps","terminals":[]}`) {
		t.Errorf("environment before start = %s, want the user's keys and no boot terminal", got)
	}
}

// Deploying the boot terminal adds sortie's install command (Builds run it, so it stays after
// restore) and replaces an older one of sortie's, but keeps an install the user set.
func TestWithBootTerminalInstall(t *testing.T) {
	t.Parallel()
	install := func(envJSON string) string {
		var obj struct {
			Install string `json:"install"`
		}
		if err := json.Unmarshal([]byte(envJSON), &obj); err != nil {
			t.Fatal(err)
		}
		return obj.Install
	}
	for _, tc := range []struct{ name, env, want string }{
		{"empty", `{}`, toolchainsInstall()},
		{"older sortie install", `{"install":"echo old | bash` + toolchainsMark + `"}`, toolchainsInstall()},
		{"user install", `{"install":"make deps"}`, "make deps"},
	} {
		deployed, err := withBootTerminal(tc.env, "true")
		if err != nil {
			t.Fatal(err)
		}
		restored, err := withBootTerminal(deployed, "")
		if err != nil {
			t.Fatal(err)
		}
		if got, kept := install(deployed), install(restored); got != tc.want || kept != tc.want {
			t.Errorf("%s: install after deploy %q, after restore %q, want %q", tc.name, got, kept, tc.want)
		}
	}
}
