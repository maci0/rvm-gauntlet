//go:build unix

package backend

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestCloudPromptTailcatSurvives drives cloudPrompt's step 1 block with a
// stub tailcat. Run twice it must converge: the second run reuses the live
// server instead of starting a second one, which would fail to bind and post
// an empty address. A server that crashes is restarted by the block's loop
// on the same saved key, so the address sortie recorded stays valid.
// A rerun after the loop itself died stops the orphaned server, takes a
// fresh dir and removes the stale one.
//
// Isolation: the block derives its workdir from the topic
// (/tmp/sortie-tailcat-<topic>.current -> /tmp/sortie-tailcat-XXXXXX), so a fresh
// random topic keeps this test off every other run's files. Only the
// recorded process groups are killed.
func TestCloudPromptTailcatSurvives(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not on PATH")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	addr := "tc" + strings.Repeat("A", 50)
	curl := `#!/bin/bash
out=""; d=""
while [ $# -gt 0 ]; do case "$1" in -o) out="$2"; shift 2;; -d) d="$2"; shift 2;; *) shift;; esac; done
[ -n "$out" ] && echo dummy > "$out"
# $HOME/curlfail, when present, fails post attempts (a rejected/rate-limited
# address report): the run must fail without a marker, and the next run
# post again rather than skipping on a nonexistent delivery.
if [ -n "$d" ] && [ -e "$HOME/curlfail" ]; then echo "$d" >> "$HOME/postfails"; exit 1; fi
[ -n "$d" ] && echo "$d" >> "$HOME/posts"
exit 0
`
	// The stub server models its bound port by its own live pid, and
	// prints the line tailcat prints when serving a saved key.
	tar := `#!/bin/bash
cat > tailcat <<'EOS'
#!/bin/bash
if [ "$1" = genkey ]; then echo key > "${2#--key=}"; echo "# wrote file"; exit 0; fi
case "$*" in *--key=*/tc.private.json*) ;; *) echo "no saved key: $*" >&2; exit 3;; esac
echo started >> "$HOME/starts"
if [ -s "$HOME/server.pid" ] && kill -0 "$(cat "$HOME/server.pid")" 2>/dev/null; then echo "bind: address already in use" >&2; exit 1; fi
echo $$ > "$HOME/server.pid"
echo "# Server listening with saved key \"$PWD/tc.private.json\": ` + addr + `"
exec /usr/bin/sleep 60
EOS
chmod +x tailcat
exit 0
`
	sha := "#!/bin/bash\ncat >/dev/null; exit 0\n"
	// sleep stub: the address-post retry loop backs off 18s+ between
	// attempts; real sleeps would make the failing-post case take
	// minutes. The block's other sleeps (tailcat start polling, the
	// supervisor loop's restart pause in the stub server) go through
	// the same stub only inside block runs — the stub server's loop
	// is started by the block, so its restart pause also collapses,
	// which the crash-restart check above tolerates.
	// Only long sleeps collapse: the supervisor loop's 3s restart pause
	// must stay real or it busy-restarts tailcat, while the post loop's
	// 18s+ backoffs (and the 30s address poll) become instant.
	slp := "#!/bin/bash\ncase \"${1:-0}\" in ''|*[!0-9]*) ;; *) [ \"$1\" -gt 5 ] && exit 0;; esac\nexec /usr/bin/sleep \"$@\"\n"
	for name, body := range map[string]string{"curl": curl, "tar": tar, "sha256sum": sha, "sleep": slp} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	topic := "sortie-test-" + hex.EncodeToString(raw)
	prompt, err := cloudPrompt("https://ntfy.invalid/", topic, key, 540, "", false)
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(prompt, "as written:\n")
	end := strings.Index(prompt, "\n2. Then")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("prompt shape changed; cannot extract step 1:\n%s", prompt)
	}
	blockPath := filepath.Join(home, "block.sh")
	if err := os.WriteFile(blockPath, []byte(prompt[start+len("as written:\n"):end]+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := "/tmp/sortie-tailcat-" + topic + ".current"
	tcDir := func() string {
		dir, _ := os.Readlink(link)
		return dir
	}
	readPID := func(path string) int {
		b, err := os.ReadFile(path)
		if err != nil {
			return 0
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return pid
	}
	alive := func(pid int) bool { return pid > 1 && syscall.Kill(pid, 0) == nil }
	count := func(name, sub string) int {
		b, _ := os.ReadFile(filepath.Join(home, name))
		return strings.Count(string(b), sub)
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !ok(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	var groups []int
	t.Cleanup(func() {
		for _, g := range groups {
			_ = syscall.Kill(-g, syscall.SIGKILL)
		}
		if dir := tcDir(); dir != "" {
			if pid := readPID(filepath.Join(dir, "tc.pid")); pid > 1 {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
			if target, err := os.Readlink("/tmp/tc.log"); err == nil && target == filepath.Join(dir, "tc.log") {
				_ = os.Remove("/tmp/tc.log")
			}
			_ = os.RemoveAll(dir)
		}
		_ = os.Remove(link)
	})
	// runBlock is safe to call from several goroutines; run fails the test.
	var groupsMu sync.Mutex
	runBlock := func() error {
		cmd := exec.Command("bash", blockPath)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if pid := readPID(filepath.Join(tcDir(), "tc.pid")); pid > 1 {
			groupsMu.Lock()
			groups = append(groups, pid)
			groupsMu.Unlock()
		}
		if err != nil {
			return fmt.Errorf("step 1 block: %w\n%s", err, out)
		}
		return nil
	}
	run := func() {
		t.Helper()
		if err := runBlock(); err != nil {
			t.Fatal(err)
		}
	}

	// The boot terminal and the agent's step 1 can run the block at once:
	// flock makes the second wait and reuse the first one's server.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = runBlock() })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	run()
	if n := count("starts", "started"); n != 1 {
		t.Fatalf("tailcat started %d times over concurrent and live reruns, want 1", n)
	}
	// A live-server rerun must not re-post the same address: the first
	// post already delivered it, and a duplicate ntfy notification is
	// the external effect step 1 exists to make exactly once.
	if n := count("posts", "tailcat="+addr); n != 1 {
		b, _ := os.ReadFile(filepath.Join(home, "posts"))
		t.Fatalf("address posts after live rerun = %q, want exactly 1 post", b)
	}

	// Crash: the loop restarts the server on the same key and address.
	first := readPID(filepath.Join(home, "server.pid"))
	_ = syscall.Kill(first, syscall.SIGKILL)
	// The restarted server writes its pid before it prints the address, so the
	// wait is on the address line itself, not on the new pid.
	waitFor("the loop to restart tailcat", func() bool {
		pid := readPID(filepath.Join(home, "server.pid"))
		log, _ := os.ReadFile(filepath.Join(tcDir(), "tc.log"))
		return pid != first && alive(pid) && strings.Count(string(log), addr) >= 2
	})
	log, err := os.ReadFile(filepath.Join(tcDir(), "tc.log"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(log), addr); n != 2 {
		t.Errorf("tc.log has the address %d times after a restart, want 2 (one per start):\n%s", n, log)
	}

	// The loop dies and leaves its server orphaned: a rerun stops the
	// orphan and starts afresh in a new dir.
	stale := tcDir()
	orphan := readPID(filepath.Join(home, "server.pid"))
	_ = syscall.Kill(readPID(filepath.Join(stale, "tc.pid")), syscall.SIGKILL)
	run()
	waitFor("the orphaned server to stop", func() bool { return !alive(orphan) })
	if tcDir() == stale {
		t.Errorf("rerun after the loop died kept stale dir %s", stale)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale dir %s not removed (err=%v)", stale, err)
	}
	// The fresh dir after the loop died has no posted marker, so it
	// posts once — total 2 (first dir + fresh dir), never the live
	// rerun's suppressed duplicate.
	if n := count("posts", "tailcat="+addr); n != 2 {
		b, _ := os.ReadFile(filepath.Join(home, "posts"))
		t.Errorf("address posts = %q, want one post per dir (2 total)", b)
	}

	// A post that never succeeded leaves no marker: drop the marker
	// (as if the first run's posts all failed), then with curl still
	// failing a live-server rerun exits nonzero without writing one,
	// and — once curl recovers — posts exactly once more.
	if err := os.Remove(filepath.Join(tcDir(), "posted")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "curlfail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	func() {
		cmd := exec.Command("bash", blockPath)
		cmd.Env = []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("step 1 block with failing address post: exited 0 (%s), want nonzero", out)
		}
	}()
	if _, err := os.Stat(filepath.Join(tcDir(), "posted")); !os.IsNotExist(err) {
		t.Errorf("posted marker exists after all posts failed (err=%v): a rerun would skip a delivery that never happened", err)
	}
	if err := os.Remove(filepath.Join(home, "curlfail")); err != nil {
		t.Fatal(err)
	}
	run()
	if b, _ := os.ReadFile(filepath.Join(tcDir(), "posted")); string(b) != addr {
		t.Errorf("posted marker = %q after recovered post, want %q", b, addr)
	}
	if n := count("posts", "tailcat="+addr); n != 3 {
		b, _ := os.ReadFile(filepath.Join(home, "posts"))
		t.Errorf("address posts = %q, want one per dir plus the recovered unposted dir (3 total)", b)
	}
}
