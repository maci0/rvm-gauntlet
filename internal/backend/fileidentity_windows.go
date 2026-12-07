//go:build windows

package backend

import (
	"os"
	"syscall"
)

// fileIdentity returns a process-stable token of st on Windows. Windows has
// no inode in the portable API; the file index from
// GetFileInformationByHandle is the equivalent identity, exposed via
// (*FileInfo).Sys as *syscall.ByHandleFileInformation on newer Go.
func fileIdentity(st os.FileInfo) (uint64, uint64) {
	if sys, ok := st.Sys().(*syscall.ByHandleFileInformation); ok {
		return uint64(sys.VolumeSerialNumber), (uint64(sys.FileIndexHigh) << 32) | uint64(sys.FileIndexLow)
	}
	return 0, 0
}
