// Package execctx runs git, gh, tmux and external providers. On context cancellation,
// helpers cannot hold captured output pipes past the caller's deadline. Unix cancels
// the process group (execctx_unix.go). Windows uses exec.CommandContext (execctx_windows.go).
package execctx

import "time"

// waitBound limits pipe draining after child exit or context cancellation.
// Descendants outside the process group (setsid or daemonizing helpers) can
// hold inherited pipes open past the deadline. Tests shorten the bound.
var waitBound = 5 * time.Second
