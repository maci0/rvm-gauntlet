//go:build windows

package session

import (
	"fmt"
	"os"
)

// openSessionFile is the Windows counterpart of the unix guard: refuse
// a symlink (Lstat) and a non-regular file. Windows ACLs have no
// portable uid/perm equivalent in the stdlib, so ownership and mode
// widening cannot be checked here; the 0700/0600 POSIX modes save()
// writes are not ACLs on Windows. The symlink refusal still closes
// the planted-link path on this platform.
func openSessionFile(path string) (*os.File, error) {
	li, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if li.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("is a symlink")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("not a regular file")
	}
	return f, nil
}
