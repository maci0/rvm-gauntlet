package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCloudPromptRerunDoesNotRestartTailcat: the block in cloudPrompt's
// step 1 is the code an agent re-runs when its first attempt fails
// ambiguously (interrupted after the server started, retried by the
// agent or a second turn). Run twice it must converge: the second run
// reuses the live server's log instead of starting tailcat again — a
// second start fails to bind the listening address and truncates
// /tmp/tc.log to the bind error, so the address harvest then posts
// empty, and the topic gains an empty report alongside the real one.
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
	prompt, err := cloudPrompt("https://ntfy.invalid/", "rvm-test", key, 540)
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
	// The block cds to /tmp and writes /tmp/tc.log; HOME only carries the
	// stubs' ledger files. Remove any stale /tmp artefacts first.
	_ = os.Remove("/tmp/tc.log")
	_ = os.Remove("/tmp/tc.tgz")
	_ = os.Remove("/tmp/tailcat")
	t.Cleanup(func() {
		_ = os.Remove("/tmp/tc.log")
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
	run()
	starts, _ := os.ReadFile(filepath.Join(home, "starts"))
	if n := strings.Count(string(starts), "started"); n != 1 {
		t.Errorf("tailcat started %d times across two step-1 runs, want 1:\n%s", n, starts)
	}
	posts, _ := os.ReadFile(filepath.Join(home, "posts"))
	if n := strings.Count(string(posts), "tailcat=tc"); n != 2 {
		t.Errorf("address posts = %q, want the real address posted by both runs", posts)
	}
	if strings.Contains(string(posts), "tailcat=\n") || strings.HasSuffix(string(posts), "tailcat=") {
		t.Errorf("rerun posted an empty address (log truncated by a second start): %q", posts)
	}
	log, _ := os.ReadFile("/tmp/tc.log")
	if !strings.Contains(string(log), "address: tc") {
		t.Errorf("/tmp/tc.log lost the address after rerun: %q", log)
	}
	// Kill the stub server so no process outlives the test.
	_ = exec.Command("pkill", "-f", "sleep 60").Run()
}
