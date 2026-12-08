package cli

import "github.com/maci0/rvm-gauntlet/internal/textbound"

// pruneLogTemps sweeps stranded per-ID temp files in logDir left by a
// killed rm: saveRunLog and writeDroppedWork defer their Remove, which
// SIGKILL never runs, and a salvaged log temp is up to maxLogBytes.
// Only this session's own ID prefix is swept, so a concurrent rm of a
// different session keeps its live temp; StaleTempMaxAge is far past
// any publisher's seconds-old temp. A stranded temp for an ID nobody
// touches again stays until that ID's next rm, which is exactly the
// rerun that would otherwise collide with it. pruneLogTempsOnApp is the
// App-clock variant used by live paths; pruneLogTemps stays for callers
// with no App (tests, writeDroppedWork's plain form).
func pruneLogTemps(logDir, id string) {
	textbound.PruneStaleTemps(logDir, id+".*.tmp", textbound.StaleTempMaxAge)
}

func pruneLogTempsOnApp(a *App, logDir, id string) {
	textbound.PruneStaleTempsAt(logDir, id+".*.tmp", textbound.StaleTempMaxAge, a.now())
}
