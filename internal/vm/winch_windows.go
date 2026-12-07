//go:build windows

package vm

import "os"

// winchSignal returns a channel that never fires: Windows consoles do not deliver
// SIGWINCH, so there is nothing to forward.
func winchSignal() (c chan os.Signal, stop func()) {
	return make(chan os.Signal), func() {}
}
