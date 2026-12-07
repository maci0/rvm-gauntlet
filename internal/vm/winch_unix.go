//go:build !windows

package vm

import (
	"os"
	"os/signal"
	"syscall"
)

// winchSignal is SIGWINCH where the platform delivers it (Unix). Windows has no
// equivalent signal; resize is simply not forwarded there.
func winchSignal() (c chan os.Signal, stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	return ch, func() { signal.Stop(ch) }
}
