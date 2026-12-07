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
			return &trustLock{path: lockPath, f: f}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("trust lock %s: %w", lockPath, err)
		}
		if fi, serr := os.Stat(lockPath); serr == nil && time.Since(fi.ModTime()) > staleAfter {
			_ = os.Remove(lockPath) // crashed holder; retry the create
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
	_ = os.Remove(l.path)
}
