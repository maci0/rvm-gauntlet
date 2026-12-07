// Package ntfy receives the VM's tailcat address through an ntfy.sh topic.
package ntfy

import (
	"bufio"
	"context"
	"crypto/rand"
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
)

// defaultBase is the public ntfy server.
const defaultBase = "https://ntfy.sh/"

const (
	pollEvery   = 5 * time.Second
	pollTimeout = 30 * time.Second
)

// NewTopic returns a random topic; it is the only secret protecting the address report, and the address
// alone grants nothing without the SSH key. Production must use crypto/rand: a predictable topic would
// let anyone post a fake tailcat address ahead of the VM. Tests/simulations pass their own reader
// to NewTopicFrom instead.
func NewTopic() string {
	topic, err := NewTopicFrom(rand.Reader)
	if err != nil {
		// crypto/rand failure is a broken invariant, not an operating error:
		// a zero topic here would be guessable by anyone. Panic like
		// text/template.Must rather than launching on a predictable topic.
		panic(fmt.Sprintf("ntfy: crypto/rand: %v", err))
	}
	return topic
}

// NewTopicFrom is NewTopic over r. Exported only as the test/simulation seam; wiring it to a seeded
// reader in production would make the VM address steerable by whoever guesses the seed. A short
// or failing read is an error, never a zero-padded topic: the zero topic is public knowledge.
func NewTopicFrom(r io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", fmt.Errorf("ntfy topic entropy: %w", err)
	}
	return "rvm-" + hex.EncodeToString(b), nil
}

// errConflict marks a poll that saw two different tailcat addresses. It is
// permanent: retrying until the address timeout cannot resolve which VM to
// trust, so WaitAddress returns it at once instead of burning the whole wait.
var errConflict = errors.New("conflicting tailcat addresses")

var addrRe = regexp.MustCompile(`tailcat=(tc[A-Za-z0-9_-]{20,})`)

// errConflict marks a poll that saw two different tailcat addresses. It is
// permanent: retrying until the address timeout cannot resolve which VM to
// trust, so WaitAddress returns it at once instead of burning the whole wait.
// Retrying cannot un-post the second report, and waiting out the timeout only
// hides the security refusal the caller must act on.
var errConflict = errors.New("conflicting tailcat addresses")

// Client reads messages from an ntfy server.
type Client struct {
	Base string // server URL with trailing slash
	HTTP *http.Client
	// PollEvery overrides the poll interval between retries; zero uses pollEvery (5s). Tests set it small so one
	// failed poll need not cost five seconds.
	PollEvery time.Duration
}

// Default is a client for ntfy.sh.
func Default() *Client {
	return &Client{Base: defaultBase, HTTP: &http.Client{Timeout: pollTimeout}}
}

// WaitAddress polls topic until a message carries "tailcat=<address>", the timeout passes, or alive
// returns an error. alive runs every poll so a refused or failed agent ends the wait at once. Failed
// polls (network errors, 429s) are retried until the timeout, except a conflicting-address poll
// (errConflict), which refuses at once rather than after the full timeout.
func (c *Client) WaitAddress(ctx context.Context, topic string, timeout time.Duration, alive func() error) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	every := c.PollEvery
	if every <= 0 {
		every = pollEvery
	}
	var lastErr error
	for {
		addr, err := c.poll(ctx, topic)
		if addr != "" {
			return addr, nil
		}
		if errors.Is(err, errConflict) {
			return "", err // permanent: another poster owns this topic; waiting cannot resolve it
		}
		if err != nil {
			lastErr = err
		}
		if err := alive(); err != nil {
			return "", err
		}
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return "", fmt.Errorf("no tailcat address from the VM within %s (last poll error: %v)", timeout, lastErr)
			}
			return "", fmt.Errorf("no tailcat address from the VM within %s", timeout)
		case <-time.After(every):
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
	hc := c.HTTP
	if hc == nil {
		hc = Default().HTTP
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// Same shape as the GitHub and Connect clients: status plus a capped,
		// trimmed body snippet, so a 400/404/429 from the server is actionable
		// instead of a bare status line. WaitAddress retries every poll error
		// until its timeout, so the detail lands in the timeout message.
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if s := strings.TrimSpace(string(msg)); s != "" {
			return "", fmt.Errorf("ntfy: %s: %s", resp.Status, s)
		}
		return "", fmt.Errorf("ntfy: %s", resp.Status)
	}
	var addr string
	sc := bufio.NewScanner(resp.Body)
	// Raise the 64KiB scanner cap: an oversized line must not silently truncate the stream (and
	// with it a later, genuine message) while an earlier fake one still wins.
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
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
				return "", fmt.Errorf("%w %q and %q on topic %s; refusing", errConflict, addr, s[1], topic)
			}
		}
	}
	return addr, sc.Err()
}
