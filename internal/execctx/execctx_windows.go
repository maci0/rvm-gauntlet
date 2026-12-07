//go:build windows

// Windows has no process groups to signal: Command is plain
// exec.CommandContext, whose Cancel terminates the child process.
package execctx

import (
	"context"
	"os/exec"
	"time"
)

// waitBound caps how long Run waits for captured-output pipes to reach
// EOF after the child exits or ctx cancels (a descendant holding the
// inherited pipes would otherwise block Run past ctx's deadline).
// Mirrors the unix build; a var so tests can shrink it.
var waitBound = 5 * time.Second

// Command is exec.CommandContext: cancelling ctx terminates the child.
func Command(ctx context.Context, name string, arg ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, arg...)
	c.WaitDelay = waitBound
	return c
}
