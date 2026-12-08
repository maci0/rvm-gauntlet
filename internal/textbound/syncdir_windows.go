//go:build windows

package textbound

import (
	"os"

	"golang.org/x/sys/windows"
)

// syncDirHandle flushes a directory handle on Windows. File.Sync on a
// directory opened via os.Open fails there (directoriessync unsupported), so
// every durable publish in this package (session store, release cache,
// CLI logs, trust files) would fail on Windows even though the binary
// is cross-compiled for windows/amd64. FlushFileBuffers on the same handle
// is the windows equivalent; os.Open gives a handle FlushFileBuffers accepts.
func syncDirHandle(d *os.File) error {
	return windows.FlushFileBuffers(windows.Handle(d.Fd()))
}
