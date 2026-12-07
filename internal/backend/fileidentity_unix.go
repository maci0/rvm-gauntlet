//go:build unix

package backend

import (
	"os"
	"syscall"
)

// fileIdentity returns the (device, inode) token of st on unix platforms.
func fileIdentity(st os.FileInfo) (uint64, uint64) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return uint64(sys.Dev), uint64(sys.Ino)
	}
	return 0, 0
}
