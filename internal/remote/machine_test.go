package remote

import (
	"runtime"
	"testing"
)

// machineOnly skips a test that runs a machine script on this host: machines run Linux (bash 4.4+,
// GNU tools), and stock macOS has bash 3.2 and BSD tools, so a failure there says nothing about a
// machine.
func machineOnly(t testing.TB) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skipf("machine scripts run on Linux, not %s", runtime.GOOS)
	}
}
