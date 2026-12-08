package textbound

import (
	"os"
	"path/filepath"
	"time"
)

// StaleTempMaxAge bounds how old a stranded pattern temp may be before
// a sweep removes it. It must exceed the longest operation that holds
// such a temp; pull (whose bundle temp streams for up to pullTimeout)
// passes its own larger age. Every other publisher is a sub-second
// write+rename, so an hour leaves a hung publisher's temp long past
// any plausible repair window while still bounding growth to at most
// one stranded temp per hour of crashes.
const StaleTempMaxAge = time.Hour

// PruneStaleTemps removes plain regular files directly inside dir
// whose names match pattern (a filepath.Match pattern for the temp
// names one package creates via os.CreateTemp) and whose mtime is
// older than maxAge. It is the sweep for the kill case a deferred
// os.Remove cannot cover: SIGKILL, power loss, or a panic past the
// defer strands the temp, and every stranded pull bundle (up to
// 2 GiB) or salvaged log (up to 256 MiB) then accumulates in a
// directory nothing revisits.
//
// Safety shape, because the pattern names live in shared directories
// (.git, the state store, $HOME/.grok): only regular files directly
// in dir are unlinked (never directories or symlinks), and only past
// maxAge — a live publisher's temp is far younger than any caller's
// bound. A concurrent publisher older than maxAge (a genuinely hung
// operation) loses its temp: the publish then fails loudly where a
// stale file would have been silently kept, the right trade for a
// bounded directory. Best-effort: a missing dir or a failed remove
// (a racing sweep, permissions) is not an error; the next sweep
// retries. Callers invoke it beside temp creation, before creating
// their own temp, so a sweep can never remove the caller's live file.
func PruneStaleTemps(dir, pattern string, maxAge time.Duration) {
	PruneStaleTempsAt(dir, pattern, maxAge, time.Now())
}

// PruneStaleTempsAt is PruneStaleTemps with the sweep instant injected:
// callers holding a simulator clock (cli.App.Now) pass it so the
// staleness decision replays byte-for-byte instead of reading the host
// clock. A zero now falls back to the wall clock.
func PruneStaleTempsAt(dir, pattern string, maxAge time.Duration, now time.Time) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Add(-maxAge)
	for _, e := range ents {
		ok, err := filepath.Match(pattern, e.Name())
		if err != nil || !ok {
			continue
		}
		path := filepath.Join(dir, e.Name())
		// DirEntry.Info follows symlinks; Lstat judges the entry
		// itself, and only a plain regular file is ever unlinked.
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if fi.ModTime().Before(cutoff) {
			_ = os.Remove(path)
		}
	}
}
