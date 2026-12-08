//go:build windows

package sshtest

import (
	"errors"
	"os/exec"
)

// Windows has no process groups: setPgid is a no-op and killGroup
// always fails, so the caller falls back to killing the child alone.
func setPgid(*exec.Cmd) {}

func killGroup(int) error { return errors.New("no process groups on windows") }
