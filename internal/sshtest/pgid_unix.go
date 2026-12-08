//go:build unix

package sshtest

import (
	"os/exec"
	"syscall"
)

// setPgid puts the test command in its own process group so a hangup
// kill reaps grandchildren (which inherit the channel pipes) with it.
func setPgid(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killGroup(pid int) error {
	return syscall.Kill(-pid, syscall.SIGKILL)
}
