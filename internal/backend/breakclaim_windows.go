//go:build windows

package backend

import (
	"os"
	"syscall"
)

// openBreakClaim opens the break claim file with no sharing: a second open fails while the first
// handle is open, and the OS closes the handle if the breaker dies, so the claim cannot strand.
// The file stays after release (removing it under a waiter would split the claim across inodes).
func openBreakClaim(path string) (*os.File, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false
	}
	h, err := syscall.CreateFile(p,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0, // no sharing
		nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, false
	}
	return os.NewFile(uintptr(h), path), true
}
