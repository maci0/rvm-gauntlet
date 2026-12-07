//go:build unix

package backend

import "syscall"

func killPID(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) }
