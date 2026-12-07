// Package execctx runs local subprocesses with context cancellation that
// leaves no grandchildren behind: exec.CommandContext with process-group
// cancellation on unix, plain on Windows (execctx_unix.go /
// execctx_windows.go). For local git/gh/grok calls that must not leave
// helpers holding the captured-output pipes past the caller's deadline.
package execctx

import "time"

// waitBound caps how long Run waits for captured-output pipes to reach
// EOF after the child exits or ctx cancels. Without it, a descendant
// that escaped the process group (setsid, a daemonizing helper) keeps
// the inherited pipes open and Run blocks until that descendant exits
// on its own — past the caller's ctx deadline, which was supposed to
// bound the call. A var so tests can shrink it.
var waitBound = 5 * time.Second
