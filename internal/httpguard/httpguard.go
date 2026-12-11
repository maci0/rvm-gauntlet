// Package httpguard builds CheckRedirect functions for HTTP clients that carry
// a credential or query an operator-configured base: a redirect must not move
// the request off its initial host or drop https for http.
package httpguard

import (
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
)

// maxRedirects is net/http's default cap.
const maxRedirects = 10

// SameHost returns a CheckRedirect that runs prev first, then holds every hop
// to the initial host and scheme. label names the client in the error ("API",
// "poll", "RPC"). A rejected hop sets blocked, when non-nil, so the caller
// fails permanently instead of retrying the refusal.
func SameHost(label string, blocked *atomic.Bool, prev func(*http.Request, []*http.Request) error) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if prev != nil {
			if err := prev(req, via); err != nil {
				return err
			}
		}
		if len(via) >= maxRedirects {
			return errors.New("too many redirects")
		}
		first := via[0].URL
		if req.URL.Host != first.Host {
			setBlocked(blocked)
			return fmt.Errorf("refusing %s redirect to different host %q", label, req.URL.Host)
		}
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			setBlocked(blocked)
			return fmt.Errorf("refusing %s redirect downgrade to %q", label, req.URL.Scheme)
		}
		return nil
	}
}

func setBlocked(blocked *atomic.Bool) {
	if blocked != nil {
		blocked.Store(true)
	}
}
