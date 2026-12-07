// Package retry runs an operation again with exponential backoff while it fails transiently.
package retry

import (
	"context"
	"errors"
	"time"
)

// Policy bounds the retries of one operation.
type Policy struct {
	// Attempts is the total tries, at least 1.
	Attempts int
	// Base is the wait before the second try; it doubles each time.
	Base time.Duration
	// Max caps a single wait. Zero means uncapped (wait keeps doubling from
	// Base); a zero value must not collapse later waits to zero.
	Max time.Duration
}

// Network suits a single HTTP request or tunnel dial.
var Network = Policy{Attempts: 5, Base: 2 * time.Second, Max: 30 * time.Second}

// permanent wraps an error that retrying cannot fix.
type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// Permanent marks err as not worth retrying; Do returns it at once, unwrapped.
// A nil err stays nil, so Permanent(nil) never manufactures a failure.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err}
}

// sleep waits d or until ctx ends. It is a var so tests and a simulator can advance virtual
// time instead of burning real backoff; production wiring always leaves it as the real timer.
var sleep = func(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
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

// Do calls fn until it succeeds, returns a Permanent error, the attempts run out, or ctx ends.
func Do(ctx context.Context, p Policy, fn func() error) error {
	wait := p.Base
	var err error
	for i := 0; i < max(p.Attempts, 1); i++ {
		if err = fn(); err == nil {
			return nil
		}
		var perm permanent
		if errors.As(err, &perm) {
			return perm.err
		}
		if i >= max(p.Attempts, 1)-1 {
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
		if serr := sleep(ctx, w); serr != nil {
			return errors.Join(err, serr)
		}
		wait *= 2
		if p.Max > 0 && wait > p.Max {
			wait = p.Max
		}
	}
	return err
}
