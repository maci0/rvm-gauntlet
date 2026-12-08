//go:build !windows

package textbound

import "os"

// syncDirHandle fsyncs an open directory handle (POSIX).
func syncDirHandle(d *os.File) error {
	return d.Sync()
}
