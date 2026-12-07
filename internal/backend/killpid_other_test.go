//go:build !unix

package backend

import "os"

// killPID is a no-op off unix: syscall.Kill/SIGKILL are unix-only, and the
// stub servers this kills are bash `sleep` processes that only exist on
// unix (the test itself skips without bash). Windows vet/build of this
// package (make cross) must still compile.
func killPID(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}
