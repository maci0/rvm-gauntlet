package ntfy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// FuzzPoll fuzzes poll, the parser for ntfy topic messages. Anyone who can
// post to the (secret but guessable-by-design-bounded) topic controls these
// bytes, and poll's answer gates which VM gets the SSH keys: an accepted
// address must be exactly a tailcat= token (tc + >=20 [A-Za-z0-9_-]), the
// first distinct report wins, a second different one is ErrConflict, and
// malformed/oversized input must degrade to "no address" or an error --
// never to a guessed address, a panic, or an unbounded read.
func FuzzPoll(f *testing.F) {
	for _, body := range []string{
		`{"event":"message","message":"tailcat=` + addr + `"}` + "\n",
		`{"event":"open"}` + "\n" + `{"event":"message","message":"tailcat=` + addr + `"}` + "\n",
		`not json` + "\n" + `{"event":"message","message":"tailcat=short"}` + "\n",
		`{"event":"message","message":"tailcat=tcAAAAAAAAAAAAAAAAAAAA"}` + "\n" +
			`{"event":"message","message":"tailcat=tcBBBBBBBBBBBBBBBBBBBB"}` + "\n",
		`{"event":"message","message":"tailcat=tcAAAAAAAAAAAAAAAAAAAA"}` + "\n" +
			`{"event":"message","message":"tailcat=tcAAAAAAAAAAAAAAAAAAAA"}` + "\n",
		`{"event":"message","message":"prefix tailcat=` + addr + ` suffix"}` + "\n",
		`{"message":123}` + "\n",
		``,
		`{"event":"message","message":"tailcat="}` + "\n",
		`{"event":"message","message":"tailcat=tc` + strings.Repeat("A", 100) + `"}` + "\n",
	} {
		f.Add([]byte(body))
		f.Add([]byte(body + body))
	}
	addrReOracle := regexp.MustCompile(`tailcat=(tc[A-Za-z0-9_-]{20,})`)
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 64<<10 {
			return
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(body)
		}))
		defer srv.Close()
		c := &Client{Base: srv.URL + "/", HTTP: srv.Client()}
		got, err := c.poll(context.Background(), "topic")
		if err != nil {
			if errors.Is(err, ErrConflict) {
				// A conflict must name two different tc addresses, both
				// actually present as tailcat= tokens in the body.
				seen := map[string]bool{}
				for _, m := range addrReOracle.FindAllStringSubmatch(string(body), -1) {
					seen[m[1]] = true
				}
				if len(seen) < 2 {
					t.Fatalf("poll(%q) = ErrConflict %v but only %d distinct addresses in body", body, err, len(seen))
				}
				if got != "" {
					t.Fatalf("poll(%q) conflict returned addr %q", body, got)
				}
				return
			}
			// Scanner/transport errors (oversized line, too many messages)
			// are acceptable degradations; no address may leak with them.
			if got != "" {
				t.Fatalf("poll(%q) = %q with err %v, want empty", body, got, err)
			}
			return
		}
		// Oracle over the well-formed JSON message lines poll sees: first
		// distinct tailcat= token wins; malformed lines are skipped.
		var want string
		conflict := false
		for line := range strings.SplitSeq(string(body), "\n") {
			var m struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				continue
			}
			if s := addrReOracle.FindStringSubmatch(m.Message); s != nil {
				if want == "" {
					want = s[1]
				} else if s[1] != want {
					// poll only inspects the first match per line (like
					// FindStringSubmatch); a second line naming a different
					// address is a conflict.
					conflict = true
				}
			}
		}
		if conflict {
			t.Fatalf("poll(%q) = %q,nil; want ErrConflict (two distinct addresses)", body, got)
		}
		if got != want {
			t.Fatalf("poll(%q) = %q; want first tailcat token %q present in a JSON message line", body, got, want)
		}
		if got != "" && !addrReOracle.MatchString("tailcat="+got) {
			t.Fatalf("poll(%q) accepted %q not matching tailcat=tc[A-Za-z0-9_-]{20,}", body, got)
		}
	})
}
