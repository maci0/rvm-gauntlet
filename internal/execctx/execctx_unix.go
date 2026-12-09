//go:build unix

// Unix command execution whose cancellation kills the whole process group.
//
// exec.CommandContext's default Cancel kills only the direct child. git, gh
// and grok spawn helpers (credential helpers, transport processes) that
// inherit the captured-output pipes; on timeout or Ctrl-C they would outlive
// the child, holding the pipes so the cancelled call blocks until they exit.
// Running the child in its own process group and signalling the group on
// cancel reaps the tree together.
package execctx

import (
	"context"
	"os/exec"
	"syscall"
)

// Command is exec.CommandContext with process-group cancellation: the child
// starts in a new process group, and ctx cancellation or deadline SIGKILLs
// the group. A grandchild that creates its own session (a daemon, e.g. a tmux
// server) leaves the group and is not killed, so callers must not use this
// for commands that daemonize; waitBound still bounds Run's wait on the pipes
// it inherited.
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
