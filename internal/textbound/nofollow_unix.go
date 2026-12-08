//go:build unix

package textbound

import (
	"fmt"
	"os"
	"syscall"
)

// OpenNoFollowRegular opens path without following a final symlink and
// refuses a non-regular file. Callers reading a credential (private key,
// deploy material) must not follow a planted link to an attacker-chosen
// target in a shared/writable location; the handle is also what callers
// stat, so a swap after the check cannot redirect the read. Owner/mode
// policy stays with the caller (session files refuse wider than 0600;
// a private key may legitimately be 0644 on some setups and ssh itself
// only warns).
func OpenNoFollowRegular(path string) (*os.File, error) {
	// path is the caller's configured credential path, not user input.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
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
		return nil, fmt.Errorf("%s is not a regular file", DisplayPath(path))
	}
	return f, nil
}
