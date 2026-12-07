// Package ntfy receives the VM's tailcat address through an ntfy.sh topic.
package ntfy

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"
)

// DefaultBase is the public ntfy server.
const DefaultBase = "https://ntfy.sh/"

const (
	pollEvery   = 5 * time.Second
	pollTimeout = 30 * time.Second
)

// NewTopic returns a random topic; it is the only secret protecting the address report, and the address
// alone grants nothing without the SSH key.
func NewTopic() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	return "rvm-" + hex.EncodeToString(b)
}

var addrRe = regexp.MustCompile(`tailcat=(tc[A-Za-z0-9_-]{20,})`)

// Client reads messages from an ntfy server.
type Client struct {
	Base string // server URL with trailing slash
	HTTP *http.Client
	// PollEvery overrides the poll interval between retries; zero uses pollEvery.
	PollEvery time.Duration
}

// Default is a client for ntfy.sh.
func Default() *Client {
	return &Client{Base: DefaultBase, HTTP: &http.Client{Timeout: pollTimeout}}
}

// WaitAddress polls topic until a message carries "tailcat=<address>", the timeout passes, or alive
// returns an error. alive runs every poll so a refused or failed agent ends the wait at once. Failed
// polls (network errors, 429s) are retried until the timeout.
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+topic+"/json?poll=1", nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ntfy: %s", resp.Status)
	}
	var addr string
	sc := bufio.NewScanner(resp.Body)
	// ntfy lines are small, but Scanner's 64 KiB default would silently truncate
	// a poll containing one oversized line; allow 1 MiB lines.
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	for sc.Scan() {
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue // only well-formed message events matter
		}
		if s := addrRe.FindStringSubmatch(m.Message); s != nil {
			addr = s[1]
		}
	}
	return addr, sc.Err()
}
