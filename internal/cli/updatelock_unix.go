//go:build unix

package cli

import (
	"errors"
	"os"
	"syscall"
)

// lockInstallDir takes an exclusive flock on dir, serializing concurrent self-updates of binaries
// in it. The kernel drops the lock if the process dies, so a crashed update never blocks the next.
func lockInstallDir(dir string) (unlock func(), err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	// Closing the fd releases the flock; a read-only directory fd has nothing to flush.
	return func() { _ = f.Close() }, nil
}
