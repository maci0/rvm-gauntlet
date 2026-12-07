package backend

import (
	"net"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzParseHost fuzzes parseHost, the --rvm-host=[user@]host[:port] parser.
// Its output is dialled over SSH (host) and used as a known_hosts identity,
// so anything it accepts must be a safe net.JoinHostPort target: valid
// UTF-8, no whitespace/control or leading '-', a port in 1..65535, and a
// Lower (ASCII) / IDNA A-label (non-ASCII) host that still parses as an
// IP or hostname. It must never produce a spec that itself flags (empty
// or '-'-led user, whitespace) or one that plain SplitHostPort re-parsing
// disagrees with — dialing SplitHostPort(addr) must round-trip.
func FuzzParseHost(f *testing.F) {
	for _, s := range []string{
		"box",
		"me@box",
		"me@box:2222",
		"me@10.0.0.5",
		"[::1]:2200",
		"EXAMPLE.com",
		"Me@EXAMPLE.com:2222",
		"example.com.",
		"[FE80::1]:22",
		"a@b@box",
		"",
		"@box",
		"box:0",
		"box:99999",
		"-oProxyCommand=x",
		"box/evil",
		"box:ssh",
		"box:22:extra",
		"::1",
		"::not-an-ip",
		"-u@box",
		"u s@box",
		"box\n-evil",
		"[notanip]:22",
		"BÜCHER.example",
		"me@BÜCHER.example:2222",
		"İSTANBUL.example",
		"bücher.example:2222",
		"user@[2001:db8::1]:2200",
		"box.",
		".",
		"a..b",
		"host:22 ",
		"höst.example.:22",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, spec string) {
		if len(spec) > 512 {
			return
		}
		user, addr, err := parseHost(spec)
		if err != nil {
			return
		}
		// Accepted output must be well-formed and safe downstream.
		if !utf8.ValidString(user) || !utf8.ValidString(addr) {
			t.Fatalf("parseHost(%q) accepted invalid UTF-8: user %q addr %q", spec, user, addr)
		}
		// @ is legal in the user (parseHost splits on the last @; session.validate allows it).
		if strings.HasPrefix(user, "-") || strings.ContainsAny(user, " /;\t\r\n\v\f") {
			t.Fatalf("parseHost(%q) accepted unsafe user %q", spec, user)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("parseHost(%q) = addr %q does not SplitHostPort: %v", spec, addr, err)
		}
		n, aerr := strconv.Atoi(port)
		if aerr != nil || n < 1 || n > 65535 {
			t.Fatalf("parseHost(%q) port %q out of range", spec, port)
		}
		if host == "" || strings.HasPrefix(host, "-") || strings.ContainsAny(host, " /\t\r\n\v\f") {
			t.Fatalf("parseHost(%q) accepted unsafe host %q", spec, host)
		}
		// Host must round-trip: re-joining the split parts reproduces addr,
		// and re-parsing the spec rebuilt as [user@]addr must accept with
		// identical user/host/port — otherwise SSH config/known_hosts see a
		// different identity than parseHost validated. (addr alone omits
		// user by design; user is stored separately in the session.)
		if rejoined := net.JoinHostPort(host, port); rejoined != addr {
			t.Fatalf("parseHost(%q) addr %q does not round-trip via JoinHostPort (%q)", spec, addr, rejoined)
		}
		rebuilt := addr
		if user != "" {
			rebuilt = user + "@" + addr
		}
		user2, addr2, err := parseHost(rebuilt)
		if err != nil {
			t.Fatalf("parseHost round-trip %q rejected: %v (from %q)", rebuilt, err, spec)
		}
		if user2 != user || addr2 != addr {
			t.Fatalf("parseHost round-trip mismatch: first (%q,%q) second (%q,%q) from %q", user, addr, user2, addr2, spec)
		}
		// Non-ASCII input must yield a pure-ASCII (A-label or IP) host, never
		// raw/un-normalized or ToLower-mangled Unicode in the dialled addr.
		if !isASCIIHost(spec) && !isASCIIHost(host) {
			t.Fatalf("parseHost(%q) non-ASCII input produced non-ASCII host %q", spec, host)
		}
		// ASCII hostnames fold to lower case (host only, never user).
		if isASCIIHost(host) && net.ParseIP(host) == nil && host != strings.ToLower(host) {
			t.Fatalf("parseHost(%q) ASCII host %q not lower-cased", spec, host)
		}
	})
}
