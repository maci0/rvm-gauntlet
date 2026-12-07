package backend

import (
	"errors"
	"fmt"
	"os"
	"time"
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
	// token (lock inode) distinguishes this holder's file from a successor's
	// after a stale-break: release must not remove a lock another holder
	// re-created under the same path.
	dev, ino uint64
}

const (
	lockTimeout = 10 * time.Second
	staleAfter  = 30 * time.Second
	lockPoll    = 5 * time.Millisecond
)

func acquireTrustLock(target string) (*trustLock, error) {
	lockPath := target + ".lock"
	deadline := time.Now().Add(lockTimeout)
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
			return nil, fmt.Errorf("trust lock %s: %w", lockPath, err)
		}
		if fi, serr := os.Stat(lockPath); serr == nil && time.Since(fi.ModTime()) > staleAfter {
			// Break only the inode just observed: re-stat and remove only
			// if it is still that same (dev,ino). Between stat and remove
			// the stale holder can release and a successor can re-create
			// the path fresh; an unconditional Remove would delete the
			// successor's live lock, admitting a third holder alongside.
			if dev, ino := fileIdentity(fi); ino != 0 {
				if st, serr := os.Stat(lockPath); serr == nil {
					if d2, i2 := fileIdentity(st); d2 == dev && i2 == ino {
						_ = os.Remove(lockPath) // crashed holder; retry the create
					}
				}
			} else {
				_ = os.Remove(lockPath) // no identity available; retry the create
			}
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("trust lock %s: held by another launch for over %s", lockPath, lockTimeout)
		}
		time.Sleep(lockPoll)
	}
}

func (l *trustLock) release() {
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
}
