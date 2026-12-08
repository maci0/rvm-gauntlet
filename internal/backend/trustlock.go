package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// errFileTooLarge reports a capped read that found more than its cap.
var errFileTooLarge = errors.New("file exceeds read cap")

// readCappedFile reads at most limit+1 bytes of path, so a file larger
// than limit reports errFileTooLarge instead of buffering whole.
// The fd closes on every path.
func readCappedFile(path string, limit int) ([]byte, error) {
	if limit < 0 {
		return nil, fmt.Errorf("readCappedFile: negative limit %d", limit)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errFileTooLarge
	}
	return b, nil
}

// trustLock serializes trust-file read-modify-write across concurrent
// launches (double-launched rvm-gauntlet). Without it, two racers both read
// "not trusted yet" and both append/rename — grok gets duplicate TOML
// sections, agy settings lose one racer's entry (last rename wins).
//
// The lock is an O_EXCL file beside the target: acquisition retries for up
// to lockTimeout, and a lock observed unchanged for staleAfter is broken
// (its holder crashed; the write it guarded either landed or verifiably
// did not, and the caller re-reads state inside the lock before writing,
// so breaking is safe). lockTimeout must exceed staleAfter: a shorter
// acquire deadline times out before any lock can be observed stale, so
// recovery would be unreachable and a crashed holder would block every
// later launch forever. Release removes the file; retention is therefore
// bounded to one lock file per target, removed on every normal path.
type trustLock struct {
	path string
	f    *os.File
	// once makes release idempotent: a second release must not remove a
	// successor's lock file re-created under this path after our own
	// release (or stale-break) removed ours — the (dev,ino) check alone
	// cannot distinguish that case once our file is gone.
	once sync.Once
	// key (identity+version at acquire) distinguishes this holder's file
	// from a successor's after a stale-break: release must not remove a
	// lock another holder re-created under the same path. Identity alone
	// is insufficient — the filesystem recycles inode numbers after
	// unlink — so the mtime+size version rides along (the lock file is
	// never written after creation, so its version is stable for the
	// holder's lifetime).
	key fileKey
}

// Test seams (like AddressTimeout): production keeps these bounds; a test
// that must wait out lockTimeout shrinks it instead of burning real seconds
// (staleAfter stays far above the shrunk timeout, so the stale-break this
// package guards against still cannot fire first).
var (
	// 45s > staleAfter's 30s by construction: the acquire must stay alive
	// long enough to observe a crashed holder for staleAfter and break
	// it, yet a merely slow live holder must release well inside it.
	lockTimeout = 45 * time.Second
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

// lockMu guards lockNow/lockSleep: cli.dispatch rewires both per run
// (SetLockClock) while a trust-lock acquire poll loop may still read
// them — same shape as vm.DialSleep's guard. Writes go through
// SetLockClock, reads through lockNowTime/lockSleepFor (snapshot, then
// call outside the lock so a slow fake never stalls a rewire); tests
// assign the vars directly before any concurrent reader exists.
var lockMu sync.Mutex

func lockNowTime() time.Time {
	lockMu.Lock()
	now := lockNow
	lockMu.Unlock()
	if now != nil {
		return now()
	}
	return time.Now()
}

func lockSleepFor(d time.Duration) {
	lockMu.Lock()
	sleep := lockSleep
	lockMu.Unlock()
	if sleep != nil {
		sleep(d)
		return
	}
	time.Sleep(d)
}

// SetLockClock mirrors cli.App.Now into lockNow and cli.App.Sleep into
// lockSleep; nil keeps the real clock/timer. acquireTrustLock runs on
// Status/Release-adjacent trust paths with no Env/App, so cli.dispatch
// mirrors once per run — the same package-level shape as SetRPCSleep/SetRPCNow.
// Without it a seeded run's trust-lock deadline/stale-break still burned
// host time while every other seam stepped virtual time, and a fixed
// App.Now that never advances would spin the poll loop forever: locking
// pays only when Sleep advances the same clock Now reads.
func SetLockClock(now func() time.Time, sleep func(ctx context.Context, d time.Duration) error) {
	lockMu.Lock()
	lockNow = now
	if sleep == nil {
		lockSleep = nil
		lockMu.Unlock()
		return
	}
	lockSleep = func(d time.Duration) {
		// No ctx reaches the poll loop; Background bounds the adapter,
		// and the loop re-checks its deadline after every poll, so a
		// cancelled wait surfaces as the existing timeout error.
		_ = sleep(context.Background(), d)
	}
	lockMu.Unlock()
}

const lockPoll = 5 * time.Millisecond

// fileKey is the observed identity+version of a lock file: (dev,ino) alone
// is recycled by unlink+create, so mtime+size distinguish a successor that
// reused the number. Both fields are read back, never used as elapsed time.
type fileKey struct {
	dev, ino uint64
	mtime    time.Time
	size     int64
}

func (k fileKey) hasIdentity() bool { return k.dev != 0 || k.ino != 0 }

func lockFileKey(st os.FileInfo) fileKey {
	dev, ino := fileIdentity(st)
	return fileKey{dev: dev, ino: ino, mtime: st.ModTime(), size: st.Size()}
}

func acquireTrustLock(target string) (*trustLock, error) {
	lockPath := target + ".lock"
	disp := textbound.DisplayPath(lockPath)
	// Monotonic deadline: a wall-clock step (NTP/manual) must not shorten
	// or extend the wait. time.Now carries a monotonic reading, so
	// Sub/Before against this deadline stay monotonic.
	deadline := lockNowTime().Add(lockTimeout)
	var firstSeen time.Time
	var firstSeenKey fileKey
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			l := &trustLock{path: lockPath, f: f}
			if st, serr := f.Stat(); serr == nil {
				l.key = lockFileKey(st)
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
		// staleAfter of monotonic elapsed time; the same observed-window
		// rule applies when identity is unavailable (mtime is a version
		// token there, never an age). A live holder's critical sections
		// here are a single file read-modify-write, far shorter than
		// staleAfter, so breaking after that much continuous observation
		// of one unchanged file cannot fire under a live holder in
		// production (lockTimeout > staleAfter keeps the wait alive to
		// reach it; see the var block). Unchanged means the full observed
		// key: inode numbers are recycled after unlink, so a successor
		// file reusing the predecessor's (dev,ino) must reset the window
		// too — its mtime differs from the crashed file it replaced.
		broken := false
		if fi, serr := os.Stat(lockPath); serr == nil {
			key := lockFileKey(fi)
			if key.hasIdentity() {
				if firstSeen.IsZero() || firstSeenKey != key {
					firstSeen = lockNowTime()
					firstSeenKey = key
				} else if lockNowTime().Sub(firstSeen) > staleAfter {
					// Break only the file just observed: re-stat and
					// remove only if it is still that same file version.
					// Between stat and remove a successor can re-create
					// the path fresh; an unconditional Remove would delete
					// the successor's live lock.
					if st, serr := os.Stat(lockPath); serr == nil {
						if lockFileKey(st) == key {
							_ = os.Remove(lockPath) // crashed holder; retry the create
							broken = true
						}
					}
					firstSeen = time.Time{}
				}
			} else if firstSeen.IsZero() || firstSeenKey != key {
				// No identity: observe one unchanged file for staleAfter
				// of monotonic time, exactly like the identity path.
				// Reading mtime age against the wall clock here would
				// break a live lock after a forward clock step (NTP
				// correction, manual date change, a holder on a skewed
				// clock): the file looks hours old while its holder is
				// mid-write. firstSeen/firstSeenKey are shared with the
				// identity path; a key carrying no identity resets only
				// for itself, never another holder's window.
				firstSeen = lockNowTime()
				firstSeenKey = key
			} else if lockNowTime().Sub(firstSeen) > staleAfter {
				_ = os.Remove(lockPath) // no identity available; crashed holder; retry the create
				broken = true
				firstSeen = time.Time{}
			}
		}
		if broken {
			continue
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
			if err := l.f.Close(); err != nil {
				// A failed close can leave the lock fd open until process
				// exit; the remove below still runs, but name it — a
				// silent discard here hid exactly this once.
				fmt.Fprintf(os.Stderr, "warning: close trust lock %s: %s\n", textbound.DisplayPath(l.path), textbound.SingleLine(textbound.RedactFSErr(err).Error()))
			}
		}
		// Remove only our own lock file: if stale-break already removed it and a
		// successor re-created the path, removing it would dissolve the live
		// holder's lock and let a third racer enter alongside. The full key
		// (not identity alone) decides: a successor can reuse our inode.
		if l.key.hasIdentity() {
			st, err := os.Stat(l.path)
			if err != nil {
				return
			}
			if lockFileKey(st) != l.key {
				return
			}
		}
		if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			// Best-effort by design (the next acquirer breaks a stale
			// lock), but a stranded lock file must not be silent.
			fmt.Fprintf(os.Stderr, "warning: remove trust lock %s: %s\n", textbound.DisplayPath(l.path), textbound.SingleLine(textbound.RedactFSErr(err).Error()))
		}
	})
}
