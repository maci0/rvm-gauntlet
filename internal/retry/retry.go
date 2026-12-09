// Package retry runs an operation again with exponential backoff while it fails transiently.
package retry

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Policy bounds the retries of one operation.
type Policy struct {
	// Attempts is the total tries, at least 1.
	Attempts int
	// Base is the wait before the second try; it doubles each time.
	Base time.Duration
	// Max caps a single wait. Zero means uncapped (not zero waits).
	Max time.Duration
	// Sleep waits between tries; nil uses the package sleep var. A
	// simulator sets it to advance virtual time, so a seeded run's retries
	// replay by attempt count, not host speed. It receives every computed
	// wait, zero included, and must honor ctx like the real timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Network suits a single HTTP request or tunnel dial.
var Network = Policy{Attempts: 5, Base: 2 * time.Second, Max: 30 * time.Second}

// permanent wraps an error that retrying cannot fix.
type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks err as not worth retrying; Do returns it at once, unwrapped.
// Permanent(nil) is nil.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err}
}

// Sleep waits d or until ctx ends. A non-positive d still reports an
// already-ended ctx (no race against an immediate timer), so callers that
// exit on ctx.Err() after a nil wait stay bounded even when an injected
// wait returns nil past the deadline. Policy.Sleep, when set, overrides
// the sleep var, the process-wide test seam, which defaults to Sleep.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// sleep is Sleep behind a var so tests and a simulator can advance virtual
// time; production leaves it as Sleep. sleepMu guards it: Do runs on
// ls/status worker goroutines while a test (or a second dispatch) swaps
// it, and an unguarded read races that write (torn interface). Snapshot
// under the lock, call outside it so a slow fake cannot stall a swap, as
// the vm/backend seam guards do.
var sleep = Sleep

var sleepMu sync.Mutex

func sleepFn() func(context.Context, time.Duration) error {
	sleepMu.Lock()
	defer sleepMu.Unlock()
	return sleep
}

// maxDuration is the largest representable wait; doubling past it would
// wrap negative and turn a backoff into an immediate retry.
const maxDuration = time.Duration(1<<63 - 1)

// Do calls fn until it succeeds, returns a Permanent error, the attempts run out, or ctx ends.
func Do(ctx context.Context, p Policy, fn func() error) error {
	wait := p.Base
	attempts := max(p.Attempts, 1)
	var err error
	for attemptIndex := range attempts {
		if err = fn(); err == nil {
			return nil
		}
		if perm, ok := errors.AsType[permanent](err); ok {
			return perm.err
		}
		if attemptIndex >= attempts-1 {
			break
		}
		w := wait
		var ae afterError
		if errors.As(err, &ae) && ae.delay > w {
			w = ae.delay
		}
		if p.Max > 0 && w > p.Max {
			w = p.Max
		}
		waitFn := p.Sleep
		if waitFn == nil {
			waitFn = sleepFn()
		}
		if serr := waitFn(ctx, w); serr != nil {
			return errors.Join(err, serr)
		}
		if wait > maxDuration/2 {
			wait = maxDuration
		} else {
			wait *= 2
		}
		if p.Max > 0 && wait > p.Max {
			wait = p.Max
		}
	}
	return err
}
