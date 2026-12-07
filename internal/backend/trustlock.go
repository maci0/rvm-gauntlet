package backend

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// trustLock serializes trust-file read-modify-write across concurrent
// launches (double-launched rvm-gauntlet). Without it, two racers both read
// "not trusted yet" and both append/rename — grok gets duplicate TOML
// sections, agy settings lose one racer's entry (last rename wins).
//
// The lock is an O_EXCL file beside the target: acquisition retries for up
// to lockTimeout, then a lock older than staleAfter is broken (its holder
// crashed; the write it guarded either landed or verifiably did not, and
// the caller re-reads state inside the lock before writing, so breaking is
// safe). Release removes the file; retention is therefore bounded to one
// lock file per target, removed on every normal path.
type trustLock struct {
	path string
	f    *os.File
	// once makes release idempotent: a second release must not remove a
	// successor's lock file re-created under this path after our own
	// release (or stale-break) removed ours — the (dev,ino) check alone
	// cannot distinguish that case once our file is gone.
	once sync.Once
	// token (lock inode) distinguishes this holder's file from a successor's
	// after a stale-break: release must not remove a lock another holder
	// re-created under the same path.
	dev, ino uint64
}

// Test seams (like addressTimeout): production keeps these bounds; a test
// that must wait out lockTimeout shrinks it instead of burning real seconds
// (staleAfter stays far above the shrunk timeout, so the stale-break this
// package guards against still cannot fire first).
var (
	lockTimeout = 10 * time.Second
	staleAfter  = 30 * time.Second
	// lockNow supplies the monotonic clock for deadline/stale observation;
	// production leaves it nil (time.Now). A simulator/test sets it so the
	// acquire deadline advances on virtual time instead of the host clock.
	// The injected clock must be monotonic-consistent (Sub/Before only).
	lockNow func() time.Time
	// lockSleep waits lockPoll between tries; production leaves it nil
	// (time.Sleep). A simulator sets it to step virtual time per poll.
	lockSleep func(time.Duration)
)

func lockNowTime() time.Time {
	if lockNow != nil {
		return lockNow()
	}
	return time.Now()
}

func lockSleepFor(d time.Duration) {
	if lockSleep != nil {
		lockSleep(d)
		return
	}
	time.Sleep(d)
}

const lockPoll = 5 * time.Millisecond

func acquireTrustLock(target string) (*trustLock, error) {
	lockPath := target + ".lock"
	disp := textbound.DisplayPath(lockPath)
	// Monotonic deadline: a wall-clock step (NTP/manual) must not shorten
	// or extend the wait. time.Now carries a monotonic reading, so
	// Sub/Before against this deadline stay monotonic.
	deadline := lockNowTime().Add(lockTimeout)
	var firstSeen time.Time
	var firstSeenDev, firstSeenIno uint64
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			l := &trustLock{path: lockPath, f: f}
			if st, serr := f.Stat(); serr == nil {
				l.dev, l.ino = fileIdentity(st)
			}
			return l, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("trust lock %s: %w", disp, textbound.RedactFSErr(err))
		}
		// Stale-break by mtime age is wall-clock: a backward step makes a
		// crashed holder's lock look fresh for the step size, a forward
		// step (or a future-dated mtime from another writer/clock) makes
		// a live lock look stale and gets broken under its holder. Break
		// only when one unchanged lock file has been observed for
		// staleAfter of monotonic elapsed time; fall back to mtime only
		// when identity is unavailable.
		if fi, serr := os.Stat(lockPath); serr == nil {
			dev, ino := fileIdentity(fi)
			if dev != 0 || ino != 0 {
				if firstSeen.IsZero() || firstSeenDev != dev || firstSeenIno != ino {
					firstSeen = lockNowTime()
					firstSeenDev, firstSeenIno = dev, ino
				} else if lockNowTime().Sub(firstSeen) > staleAfter {
					// Break only the inode just observed: re-stat and
					// remove only if it is still that same (dev,ino).
					// Between stat and remove a successor can re-create
					// the path fresh; an unconditional Remove would delete
					// the successor's live lock.
					if st, serr := os.Stat(lockPath); serr == nil {
						if d2, i2 := fileIdentity(st); d2 == dev && i2 == ino {
							_ = os.Remove(lockPath) // crashed holder; retry the create
						}
					}
					firstSeen = time.Time{}
					continue
				}
			} else if lockNowTime().Sub(fi.ModTime()) > staleAfter {
				_ = os.Remove(lockPath) // no identity available; crashed holder; retry the create
				continue
			}
		}
		if lockNowTime().After(deadline) {
			return nil, fmt.Errorf("trust lock %s: held by another launch for over %s", disp, lockTimeout)
		}
		lockSleepFor(lockPoll)
	}
}

func (l *trustLock) release() {
	l.once.Do(func() {
		if l.f != nil {
			_ = l.f.Close()
		}
		// Remove only our own lock file: if stale-break already removed it and a
		// successor re-created the path, removing it would dissolve the live
		// holder's lock and let a third racer enter alongside.
		if l.ino != 0 {
			st, err := os.Stat(l.path)
			if err != nil {
				return
			}
			if dev, ino := fileIdentity(st); dev != l.dev || ino != l.ino {
				return
			}
		}
		_ = os.Remove(l.path)
	})
}
