// Package execctx runs local subprocesses (git, gh, tmux, the external
// provider) whose context cancellation leaves no helper holding the
// captured-output pipes past the caller's deadline: process-group
// cancellation on unix, plain exec.CommandContext on Windows
// (execctx_unix.go, execctx_windows.go).
package execctx

import "time"

// waitBound caps how long Run waits for captured-output pipes to reach EOF
// after the child exits or ctx cancels. Without it, a descendant that escaped
// the process group (setsid, a daemonizing helper) holds the inherited pipes
// and Run blocks until it exits, past the caller's ctx deadline. A var so
// tests can shrink it.
var waitBound = 5 * time.Second
