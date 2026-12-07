package backend

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// TestCloudPromptRerunDoesNotRestartTailcat: the block in cloudPrompt's
// step 1 is the code an agent re-runs when its first attempt fails
// ambiguously (interrupted after the server started, retried by the
// agent or a second turn). Run twice it must converge: the second run
// reuses the live server's log instead of starting tailcat again — a
// second start fails to bind the listening address and truncates
// tc.log to the bind error, so the address harvest then posts
// empty, and the topic gains an empty report alongside the real one.
//
// Isolation: the block derives its workdir from the topic
// (/tmp/rvm-tailcat-<topic>.current -> /tmp/rvm-tailcat-XXXXXX), so a
// fresh random topic per run keeps this test off every other run's
// files (the previous fixed /tmp/tc.* paths raced across runs and
// cleanup killed any "sleep 60" on the machine via pkill -f). The
// stub server pid is read from tc_dir/tc.pid and only that pid is
// killed, only in cleanup.
func TestCloudPromptRerunDoesNotRestartTailcat(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	curl := `#!/bin/bash
out=""; d=""
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift 2;; -d) d="$2"; shift 2;; *) shift;; esac; done
[ -n "$out" ] && echo dummy > "$out"
[ -n "$d" ] && echo "$d" >> "$HOME/posts"
exit 0
`
	tar := `#!/bin/bash
cat > tailcat <<'EOS'
#!/bin/bash
echo started >> "$HOME/starts"
if [ -e "$HOME/running" ]; then echo "listen tcp: bind: address already in use" >&2; exit 1; fi
touch "$HOME/running"
echo "address: tcAAAAAAAAAAAAAAAAAAAA"
exec sleep 60
EOS
chmod +x tailcat
exit 0
`
	sha := "#!/bin/bash\ncat >/dev/null; exit 0\n"
	for name, body := range map[string]string{"curl": curl, "tar": tar, "sha256sum": sha} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	topic := "rvm-test-" + hex.EncodeToString(raw) // topic names the block's /tmp workdir link
	prompt, err := cloudPrompt("https://ntfy.invalid/", topic, key, 540)
	if err != nil {
		t.Fatal(err)
	}
	// Extract step 1's shell block: the line between "Run this shell block
	// as written:" and the "2. Then keep this turn open" line.
	start := strings.Index(prompt, "as written:\n")
	end := strings.Index(prompt, "\n2. Then")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("prompt shape changed; cannot extract step 1:\n%s", prompt)
	}
	block := prompt[start+len("as written:\n") : end]
	blockPath := filepath.Join(home, "block.sh")
	if err := os.WriteFile(blockPath, []byte(block+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	tcLink := "/tmp/rvm-tailcat-" + topic + ".current"
	tcDir := func() string {
		dir, err := os.Readlink(tcLink)
		if err != nil {
			return ""
		}
		return dir
	}
	link := tcLink
	killStub := func(dir string) {
		if b, err := os.ReadFile(filepath.Join(dir, "tc.pid")); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 1 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
	linkTarget := func() string {
		target, _ := os.Readlink(link)
		return target
	}
	// Registered before running the block so a fatal mid-test still
	// kills the stub server (by its recorded pid only) and removes
	// this run's /tmp dir and link; a leaked `sleep 60` would outlive
	// the test. /tmp/tc.log is removed only while it still names this
	// run's dir.
	t.Cleanup(func() {
		dir := tcDir()
		if dir != "" {
			killStub(dir)
			_ = os.RemoveAll(dir)
		}
		_ = os.Remove(link)
		if target, err := os.Readlink("/tmp/tc.log"); err == nil && target == filepath.Join(dir, "tc.log") {
			_ = os.Remove("/tmp/tc.log")
		}
		_ = os.Remove("/tmp/tc.tgz")
		_ = os.Remove("/tmp/tailcat")
	})
	run := func() {
		t.Helper()
		cmd := exec.Command("bash", blockPath)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("step 1 block: %v\n%s", err, out)
		}
	}
	run()
	if tcDir() == "" {
		t.Fatalf("block did not create %s", tcLink)
	}
	run()
	// Server-death rerun: the stub dies, the next run must take a fresh
	// dir and remove the stale one, not accumulate /tmp trees.
	stale := linkTarget()
	if stale == "" {
		t.Fatal("no current dir after two runs")
	}
	killStub(stale)
	// The stub models the bound port with a marker file; a dead server
	// frees it, so the restart below can bind again.
	_ = os.Remove(filepath.Join(home, "running"))
	run()
	if target := linkTarget(); target == stale {
		t.Errorf("rerun after server death kept stale dir %s", stale)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale dir %s not removed (err=%v)", stale, err)
	}
	// The fresh server is a second start overall (the first died), and
	// the third run posts the address again.
	defer killStub(linkTarget())
	starts, _ := os.ReadFile(filepath.Join(home, "starts"))
	if n := strings.Count(string(starts), "started"); n != 2 {
		t.Errorf("tailcat started %d times (live rerun reuses, dead rerun restarts), want 2:\n%s", n, starts)
	}
	posts, _ := os.ReadFile(filepath.Join(home, "posts"))
	if n := strings.Count(string(posts), "tailcat=tc"); n != 3 {
		t.Errorf("address posts = %q, want the real address posted by all runs", posts)
	}
	if strings.Contains(string(posts), "tailcat=\n") || strings.HasSuffix(string(posts), "tailcat=") {
		t.Errorf("rerun posted an empty address (log truncated by a second start): %q", posts)
	}
	log, err := os.ReadFile(filepath.Join(tcDir(), "tc.log"))
	if err != nil {
		t.Fatalf("read rerun tc.log: %v", err)
	}
	if !strings.Contains(string(log), "address: tc") {
		t.Errorf("tc.log lost the address after rerun: %q", log)
	}
}
