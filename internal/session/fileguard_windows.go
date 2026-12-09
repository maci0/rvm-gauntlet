//go:build windows

package session

import (
	"fmt"
	"os"
)

// openSessionFile is the Windows counterpart of the unix guard: refuse a
// symlink (Lstat) and a non-regular file. The stdlib has no portable
// uid/perm view of Windows ACLs, and save()'s 0700/0600 modes are not ACLs
// there, so ownership and mode are unchecked; the symlink refusal still
// closes the planted-link path.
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
