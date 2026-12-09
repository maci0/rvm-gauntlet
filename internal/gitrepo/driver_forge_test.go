package gitrepo

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// A config value containing "\nlocal\tfilter.x.clean=evil" forged a fake
// local driver line in the plain tab/line listing, so driverOverrides
// neutralized filter.x even though no such local driver exists. The -z
// framing keeps the value inside its own entry: no override for x, and
// the real local driver on the next key still gets its override.
func TestDriverOverridesNoForgedLocalLine(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "filter.forge.clean", "echo a\nlocal\tfilter.x.clean=pwn")
	git("config", "filter.real.clean", "evil-cmd")
	overrides, _, _ := driverOverrides(context.Background(), []string{"-C", dir, "status"})
	joined := strings.Join(overrides, " ")
	if strings.Contains(joined, "filter.x.clean") {
		t.Fatalf("driverOverrides forged filter.x from a value: %v", overrides)
	}
	if !strings.Contains(joined, "filter.forge.clean=cat") || !strings.Contains(joined, "filter.real.clean=cat") {
		t.Fatalf("driverOverrides = %v, want forge+real neutralized", overrides)
	}
}
