// Package ntfy receives the VM's tailcat address through an ntfy.sh topic.
package ntfy

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strings"
	"time"

	"github.com/maci0/sortie/internal/retry"
	"github.com/maci0/sortie/internal/textbound"
)

// defaultBase is the public ntfy server.
const defaultBase = "https://ntfy.sh/"

const (
	pollEvery   = 5 * time.Second
	pollTimeout = 30 * time.Second
	// maxPollBytes bounds one poll body; an unauthenticated peer must not
	// force an unbounded scan (and buffer) before the timeout.
	maxPollBytes = 8 << 20
	// maxMessages bounds distinct messages scanned per poll.
	maxMessages = 4096
)

// ErrConflict reports two different tailcat addresses in one poll: someone
// else posted to the topic. Terminal: retrying cannot un-post either message.
var ErrConflict = errors.New("conflicting tailcat addresses")

// pollStatusError is a non-200 poll response, mirroring github's
// statusError and backend's rpcStatusError: the numeric Code stays
// matchable (errors.As) instead of living only in the rendered text.
// RetryAfter carries the server's Retry-After hint (429/5xx), 0 when
// absent; WaitAddress waits at least that long between polls, like the
// github and grok clients between retries.
type pollStatusError struct {
	Code       int
	Status     string // e.g. "429 Too Many Requests"
	Body       string // trimmed response body, already capped by the caller
	RetryAfter time.Duration
	// Err is a body read/drain failure, when the snippet was cut short.
	Err error
}

func (e *pollStatusError) Unwrap() error { return e.Err }

func (e *pollStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("ntfy: %s: %s", e.Status, e.Body)
	}
	return fmt.Sprintf("ntfy: %s", e.Status)
}

// TopicPrefix starts every ntfy topic NewTopicFrom produces.
const TopicPrefix = "sortie-"

// NewTopicFrom returns a random topic from r; it is the only secret protecting the address
// report, and the address alone grants nothing without the SSH key. Production passes
// crypto/rand: a predictable topic would let anyone post a fake tailcat address ahead of
// the VM. A short or failing read is an error, never a zero-padded topic: the zero topic
// is public knowledge, and zero bytes from a failed read are guessable.
func NewTopicFrom(r io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", fmt.Errorf("ntfy topic entropy: %w", err)
	}
	return TopicPrefix + hex.EncodeToString(b), nil
}

// ValidTopic reports whether topic has the shape NewTopicFrom produces:
// "sortie-" plus 32 lowercase hex chars (16 random bytes). session's
// persisted-file gate delegates here so the two cannot drift apart.
func ValidTopic(topic string) bool {
	if len(topic) != len(TopicPrefix)+32 || !strings.HasPrefix(topic, TopicPrefix) {
		return false
	}
	for _, c := range []byte(topic[len(TopicPrefix):]) {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return false
		}
	}
	return true
}

var addrRe = regexp.MustCompile(`tailcat=(tc[A-Za-z0-9_-]{20,})`)

// Client reads messages from an ntfy server.
type Client struct {
	Base string // server URL with trailing slash
	HTTP *http.Client
	// PollEvery overrides the poll interval between retries; zero uses pollEvery (5s). Tests set it small so one
	// failed poll need not cost five seconds.
	PollEvery time.Duration
	// Sleep waits between polls; nil uses a real timer. A simulator sets it to
	// advance virtual time instead of burning wall-clock poll intervals. It
	// returns ctx.Err() when ctx ends, like the real timer path.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now supplies the wall clock for HTTP-date Retry-After parsing; nil uses
	// time.Now (production). A simulator fixes it (via cli.App.Now) so a
	// date-form hint derives a reproducible wait instead of the host clock,
	// like github.Client.WithNow and backend's rpcNow.
	Now func() time.Time
}

// Default is a client for ntfy.sh.
func Default() *Client {
	return &Client{Base: defaultBase, HTTP: defaultHTTPClient}
}

// defaultHTTPClient is the process-wide poll client Default and the
// zero-value fallback in poll share, so one Transport pools connections
// across the up-to-10-minute address wait instead of a fresh http.Client
// (and an unreachable Transport idle set) per poll for a zero-value Client.
var defaultHTTPClient = &http.Client{Timeout: pollTimeout, Transport: &http.Transport{MaxIdleConns: 2, MaxIdleConnsPerHost: 1, IdleConnTimeout: 90 * time.Second}}

// WithSleep sets the poll wait; nil keeps the real timer. Production
// wiring passes cli.App.Sleep so a simulated run polls on virtual time
// instead of burning the real 5s intervals. Returns c for chaining.
func (c *Client) WithSleep(sleep func(ctx context.Context, d time.Duration) error) *Client {
	c.Sleep = sleep
	return c
}

// WithNow sets the client clock for HTTP-date Retry-After parsing; nil
// keeps time.Now. Production wiring passes cli.App.Now so a simulated run
// derives every Retry-After wait from the one seeded instant. Returns c
// for chaining at construction sites.
func (c *Client) WithNow(now func() time.Time) *Client {
	c.Now = now
	return c
}

func (c *Client) nowTime() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// sleep waits d through the injected Sleep seam, or a real timer when unset.
func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	return retry.Sleep(ctx, d)
}

// WaitAddress polls topic until a message carries "tailcat=<address>", the timeout passes, or alive
// returns an error. alive runs every poll so a refused or failed agent ends the wait at once. Failed
// polls (network errors, 429s, 5xx) are retried until the timeout, except a conflicting-address poll
// (ErrConflict) and a permanent status (other 4xx), which return at once rather than after the
// full timeout.
func (c *Client) WaitAddress(ctx context.Context, topic string, timeout time.Duration, alive func() error) (string, error) {
	parent := ctx
	// With an injected Sleep the timeout is a virtual budget (sum of waits),
	// not a real context deadline: a fake that steps an hour per poll must
	// time out on virtual time, not spin in real time until the host
	// deadline fires. Polls still receive the parent ctx so caller
	// cancellation stays visible in both modes.
	virtual := c.Sleep != nil
	if !virtual {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	every := c.PollEvery
	if every <= 0 {
		every = pollEvery
	}
	var lastErr error
	var elapsed time.Duration // virtual time spent waiting (Sleep-injected mode)
	timeoutErr := func() (string, error) {
		if perr := parent.Err(); perr != nil {
			return "", perr
		}
		if lastErr != nil {
			return "", fmt.Errorf("no tailcat address from the VM within %s (last poll error: %w)", timeout, lastErr)
		}
		return "", fmt.Errorf("no tailcat address from the VM within %s", timeout)
	}
	for {
		// Virtual budget: accumulated waits past `timeout` stop further
		// polling without any real clock firing. Checked at loop top so
		// the initial poll (elapsed=0) always runs.
		if virtual && elapsed >= timeout && elapsed > 0 {
			return timeoutErr()
		}
		addr, err := c.poll(ctx, topic)
		if addr != "" {
			return addr, nil
		}
		if errors.Is(err, ErrConflict) {
			return "", err // permanent: another poster owns this topic; waiting cannot resolve it
		}
		var pse *pollStatusError
		if errors.As(err, &pse) && pse.Code != http.StatusTooManyRequests && pse.Code < 500 {
			// Permanent status (400 bad topic, 404, 401/403 on a custom
			// server): waiting cannot resolve it, like the github/grok
			// clients' Permanent classification. Surface the coded error
			// at once instead of polling to the full address timeout.
			return "", err
		}
		wait := every
		if err != nil {
			// A poll that starts with the budget nearly spent fails in the
			// transport with the ctx deadline, not with the server's
			// answer: recording it would overwrite the real last poll
			// error (e.g. a 429) with "context deadline exceeded". Keep
			// the earlier error when this one is only the deadline —
			// unless the caller cancelled (parent), which the exits
			// below surface separately.
			if lastErr == nil || parent.Err() != nil || !(errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
				lastErr = err
			}
			// Honor the server's Retry-After (429 rate limits, 5xx) as a
			// floor over the poll interval, like the github/grok clients
			// between retries — but never past the wait budget: the
			// hint is server-controlled (an HTTP-date a year out, or a
			// hostile delta at the duration ceiling), and sleeping it
			// whole would park the loop blind for that long in real
			// mode, where ctx is the only bound and it fires only at
			// `timeout` — the VM's address could arrive long before the
			// hinted retry moment and stay unseen until the deadline,
			// misreported as a timeout. Cap at what remains of the
			// budget; the hint still stretches a single wait to the
			// deadline, never beyond it.
			var se *pollStatusError
			if errors.As(err, &se) && se.RetryAfter > wait {
				wait = se.RetryAfter
			}
			if timeout > 0 && wait > timeout {
				wait = timeout
			}
		}
		if err := alive(); err != nil {
			return "", err
		}
		if err := c.sleep(ctx, wait); err != nil {
			// Caller cancellation/deadline must stay errors.Is-visible so
			// Main maps Ctrl-C to 130, not a generic timeout exit 1.
			return timeoutErr()
		}
		elapsed += wait
		// Real mode bounds here via ctx's deadline; virtual mode bounds at
		// the top of the next iteration via `elapsed`. Either way a wait
		// stepping past `timeout` must not spin polls forever.
		if !virtual {
			select {
			case <-ctx.Done():
				return timeoutErr()
			default:
			}
		}
	}
}

func (c *Client) poll(ctx context.Context, topic string) (string, error) {
	// PathEscape: a topic containing '/', '?' or '#' (only possible from a
	// direct Client caller; NewTopic never produces one) must stay one
	// path segment, not reshape the request URL.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+neturl.PathEscape(topic)+"/json?poll=1", nil)
	if err != nil {
		return "", err
	}
	hc := pollClient(c.HTTP)
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// Same shape as the GitHub and Connect clients: a coded status
		// error plus a capped, trimmed body snippet, so a 400/404/429
		// from the server is actionable instead of a bare status line.
		// WaitAddress retries transient poll errors (429/5xx, network)
		// until its timeout, so the detail lands in the timeout message;
		// its Retry-After hint sets the next wait, like the sibling
		// clients. A permanent status (other 4xx) returns at once.
		// ReadSnippet drains up to 1 MiB for connection reuse; an empty
		// snippet leaves Body empty and renders the status alone.
		body, rerr := textbound.StatusSnippet(resp.Body)
		pe := &pollStatusError{Code: resp.StatusCode, Status: resp.Status, Body: body, Err: rerr}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			pe.RetryAfter = retry.ParseRetryAfter(resp.Header, c.nowTime())
		}
		return "", pe
	}
	var addr string
	// One byte past the cap is enough to tell an oversized body; nothing beyond it is read.
	cr := &countingReader{r: io.LimitReader(resp.Body, maxPollBytes+1)}
	sc := bufio.NewScanner(cr)
	// Raise the 64KiB scanner cap: an oversized line must not silently truncate the stream (and
	// with it a later, genuine message) while an earlier fake one still wins.
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for n := 0; sc.Scan(); n++ {
		if n >= maxMessages {
			return "", fmt.Errorf("ntfy: too many messages in one poll")
		}
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue // only well-formed message events matter
		}
		if s := addrRe.FindStringSubmatch(m.Message); s != nil {
			if addr == "" {
				addr = s[1] // first report wins
			} else if s[1] != addr {
				// Two different addresses in one poll means someone else posted to the topic:
				// refuse rather than guess which VM to trust with the SSH keys.
				// Drain (bounded) before returning so the connection can be
				// reused instead of discarded unread; poll=1 ends server-side.
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
				// Neither address nor topic is echoed: the topic is the
				// capability secret for this channel, and both addresses
				// are peer-supplied.
				return "", fmt.Errorf("%w two different addresses on the polling topic; refusing", ErrConflict)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	if cr.n > maxPollBytes {
		// Bail without draining: the body already overran the poll cap, and
		// reading the rest only to reuse the connection would let an
		// unauthenticated peer make every poll pay for its whole body.
		return "", fmt.Errorf("ntfy: poll body exceeds %d bytes", maxPollBytes)
	}
	// Scanner stopped at the first address; drain the rest (bounded) so
	// the next poll reuses this connection instead of paying a handshake.
	textbound.DrainBody(resp.Body)
	return addr, nil
}

// pollClient is the poll client with redirects held to the initial
// host: the base is operator-configured, and a redirect to another host
// (or an https->http downgrade on the same host) must not bounce the
// poll at an internal/metadata endpoint, mirroring the github/grok
// clients. The shared client is copied, never mutated; a test-set
// CheckRedirect still runs first.
func pollClient(base *http.Client) *http.Client {
	if base == nil {
		base = defaultHTTPClient
	}
	hc := *base
	prev := base.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if prev != nil {
			if err := prev(req, via); err != nil {
				return err
			}
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		first := via[0].URL
		if req.URL.Host != first.Host {
			return fmt.Errorf("refusing poll redirect to different host %q", req.URL.Host)
		}
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			return fmt.Errorf("refusing poll redirect downgrade to %q", req.URL.Scheme)
		}
		return nil
	}
	return &hc
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
