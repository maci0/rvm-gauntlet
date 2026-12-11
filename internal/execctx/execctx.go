// Package execctx runs local subprocesses (git, gh, tmux, the external
// provider) whose context cancellation leaves no helper holding the
// captured-output pipes past the caller's deadline: process-group
// cancellation on unix, plain exec.CommandContext on Windows
// (execctx_unix.go, execctx_windows.go).
package execctx

import "time"

// waitBound limits pipe draining after child exit or context cancellation.
// Descendants outside the process group (setsid or daemonizing helpers) can
// hold inherited pipes open past the deadline. Tests shorten the bound.
var waitBound = 5 * time.Second
