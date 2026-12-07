//go:build unix

// Unix command execution whose cancellation kills the whole process group.
//
// exec.CommandContext's default Cancel kills only the direct child. The
// foreground tools run here (git, gh, grok) spawn helpers of their own —
// credential helpers, transport processes — that inherit the captured-output
// pipes: on timeout or Ctrl-C the direct child dies but the grandchildren
// live on, holding the pipes (a cancelled call then blocks until they exit
// on their own) and otherwise outliving the operation that spawned them.
// Putting the child in its own process group and signalling the group on
// cancel reaps the tree together.
package execctx

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// waitBound caps how long Run waits for captured-output pipes to reach
// EOF after the child exits or ctx cancels. Without it, a descendant
// that escaped the process group (setsid, a daemonizing helper) keeps
// the inherited pipes open and Run blocks until that descendant exits
// on its own — past the caller's ctx deadline, which was supposed to
// bound the call. A var so tests can shrink it.
var waitBound = 5 * time.Second

// Command is exec.CommandContext with process-group cancellation: the child
// starts in a new process group, and cancelling ctx (or the deadline)
// SIGKILLs the group, not just the child. A grandchild that creates its own
// session (a deliberate daemon, e.g. a tmux server) leaves the group and is
// not killed — callers must not use this for commands that daemonize —
// but waitBound still bounds Run's wait on the pipes it inherited.
func Command(ctx context.Context, name string, arg ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, arg...)
	c.WaitDelay = waitBound
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		// Negative pid: the child's whole group. Already-gone group is fine.
		if err := syscall.Kill(-c.Process.Pid, syscall.SIGKILL); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
	return c
}
