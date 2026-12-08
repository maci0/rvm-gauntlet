package backend

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/remote"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/vm"
)

// statusTimeout bounds the reachability probe behind ssh's Status.
const statusTimeout = 20 * time.Second

// sshServer is a machine you own, reached over plain SSH and verified against ~/.ssh/known_hosts. It
// needs bash, git, tmux, curl and a SHA-256 tool (sha256sum or shasum); Zig projects also need jq and xz.
type sshServer struct{ user, addr string }

func init() {
	Register("ssh", func(opts map[string]string) (Backend, error) {
		user, addr, err := parseHost(opts["host"])
		if err != nil {
			return nil, err
		}
		return sshServer{user, addr}, nil
	})
}

// parseHost splits "[user@]host[:port]" into the user (empty: the local user) and host:port.
func parseHost(spec string) (user, addr string, err error) {
	if spec == "" {
		return "", "", fmt.Errorf("the ssh backend needs --rvm-host=[user@]host[:port]")
	}
	// NFC the whole spec once, before splitting: the host is NFC-folded
	// below (known_hosts/DNS compare the NFC/A-label form byte-for-byte),
	// but the user was stored verbatim — an NFD-spelled login (e + U+0301
	// from macOS input) persisted NFD while every other identity path
	// here is NFC, and SSH compares user names byte-for-byte, so the
	// dialed login differed from the account the NFC spelling names.
	// Normalizing the spec up front folds both halves identically (no
	// '@' or ':' decomposition exists, so the split points cannot move).
	spec = norm.NFC.String(spec)
	host := spec
	if i := strings.LastIndex(spec, "@"); i >= 0 {
		user = spec[:i]
		host = spec[i+1:]
		if user == "" || strings.Contains(user, "@") {
			// A second '@' would land in the user: session validation rejects
			// '@' in users, so accepting "a@b@box" here would strand the
			// session (saved by SaveNew/Save, unloadable). Reject at parse time;
			// a user that truly contains '@' cannot round-trip through
			// "[user@]host" anyway.
			return "", "", fmt.Errorf("--rvm-host: bad user name")
		}
	}
	bracketed := strings.HasPrefix(host, "[")
	port := "22"
	hadPort := false
	if h, p, err := net.SplitHostPort(host); err == nil {
		host, port, hadPort = h, p, true
	}
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return "", "", fmt.Errorf("--rvm-host: bad port")
	}
	// Canonical decimal form: "022"/"+22" must not survive JoinHostPort,
	// or the stored addr differs byte-for-byte from what session
	// validation (canonicalSSHAddr) derives and known_hosts records.
	port = strconv.Itoa(portNum)
	// Brackets in a non-bracketed host (e.g. "]0") would make the joined
	// addr fail net.SplitHostPort, which session.validate requires.
	if host == "" || strings.ContainsAny(host, " /\t\r\n\v\f[]") || strings.HasPrefix(host, "-") || strings.ContainsFunc(host, hasHostControl) {
		return "", "", fmt.Errorf("--rvm-host: bad host name")
	}
	if strings.ContainsAny(user, " /@;\t\r\n\v\f") || strings.HasPrefix(user, "-") || !utf8.ValidString(user) || strings.ContainsFunc(user, unicode.IsSpace) || strings.ContainsFunc(user, hasHostControl) {
		return "", "", fmt.Errorf("--rvm-host: bad user name")
	}
	if bracketed {
		if net.ParseIP(host) == nil {
			return "", "", fmt.Errorf("--rvm-host: bad host name")
		}
	} else if !hadPort && strings.Contains(host, ":") {
		// Bare IPv6 and box:22:extra land here; box:ssh is caught by the port check above.
		return "", "", fmt.Errorf("--rvm-host: bad port")
	}
	// Hostnames are case-insensitive (RFC 1035 §2.3.3); known_hosts records the case the
	// user first used, and x/crypto/knownhosts compares the dialled host byte-for-byte,
	// so "EXAMPLE.com" would miss a key recorded for "example.com". Fold to lower case
	// for the host only (never a user name, which is case-sensitive), after stripping
	// trailing root dots (all of them, so re-parsing the result is stable).
	// IP literals contain no letters to fold except IPv6 hex,
	// which is also case-insensitive.
	host = strings.TrimRight(host, ".")
	// Empty DNS labels (leading dot or "..") have no valid canonical form:
	// session validation rejects them, so accepting here would persist a
	// session that can never load back (see TestParseHostRoundTrip).
	if host == "" || !utf8.ValidString(host) || strings.HasPrefix(host, ".") || strings.Contains(host, "..") {
		return "", "", fmt.Errorf("--rvm-host: bad host name")
	}
	// Normalize before validation/folding: macOS/IDNA inputs may arrive NFD,
	// while known_hosts/DNS compare the NFC (A-label) form byte-for-byte.
	// strings.ToLower alone mangles e.g. Turkish İ (U+0130) into "i̇"
	// (i + combining dot), which is not a valid label; IDNA2008 mapping
	// (idna.Lookup) handles case folding and punycode correctly, and for
	// pure-ASCII hosts reduces to the previous lowercase behaviour.
	host = norm.NFC.String(host)
	// IDNA mapping is lossy for invisible runes hasHostControl misses and
	// for case-foldable compatibility forms: two distinct U-labels can map
	// to one A-label (K folds to k, a dropped joiner vanishes). The
	// Cf/Mn checks above reject the known droppables before this point;
	// this round-trip guards the rest — an input whose ToUnicode(A-label)
	// differs from its NFC form was not itself a valid U-label, so storing
	// the A-label would silently alias two spellings onto one known_hosts
	// identity. Pure-ASCII hosts never reach IDNA.
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else if isASCIIHost(host) {
		host = strings.ToLower(host)
	} else if p, err := idna.Lookup.ToASCII(host); err != nil {
		return "", "", fmt.Errorf("--rvm-host: bad host name")
	} else {
		if u, uerr := idna.Lookup.ToUnicode(p); uerr != nil || !strings.EqualFold(norm.NFC.String(u), host) {
			return "", "", fmt.Errorf("--rvm-host: bad host name")
		}
		host = p
	}
	if host == "" || !utf8.ValidString(host) || strings.ContainsAny(host, " /\t\r\n\v") {
		return "", "", fmt.Errorf("--rvm-host: bad host name")
	}
	return user, net.JoinHostPort(host, port), nil
}

// hasHostControl reports whether r can never appear in a host or SSH user
// name: C0/C1 controls and DEL, plus Unicode format characters (zero-width
// space/joiners, bidi marks/overrides, BOM). IDNA silently strips some of
// these (U+200B in a label) instead of rejecting, so two spellings would
// collapse onto one A-label; reject them so identity stays explicit.
//
// Cf is not the whole invisible set: U+034F, U+17B4/U+17B5 and the
// variation selectors are Mn, U+115F/U+1160 are Lo fillers, and U+2028/
// U+2029 are Zl/Zp — all of which IDNA's mapping drops exactly like Cf
// (verified: "bo<U+034F>x.example" and "bo<U+FE00>x.example" both mapped
// to box.example). They are rejected here for the same reason Cf is. A
// legitimate combining mark (NFD é = e+U+0301) is none of these and still
// passes; U+180E/U+061C are Cf and already covered. The remaining
// IDNA-droppable invisibles — Mongolian free variation selectors
// (U+180B–U+180D, U+180F; verified: "bo<U+180B>cher.example" maps to
// "bocher.example", so a user carrying one passed here unchecked while
// the host spelling was refused by the A-label round-trip) and the
// shorthand/musical Cf blocks — take the same refusal. Sharing this
// set with textbound (which now drops the same runes from display
// snippets, and refuses them in session fields via HasControl) keeps
// one definition of "invisible" across the layers.
func hasHostControl(r rune) bool {
	if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
		return true
	}
	if unicode.Is(unicode.Cf, r) {
		return true
	}
	switch r {
	case 0x034f, 0x115f, 0x1160, 0x17b4, 0x17b5, 0x2028, 0x2029,
		0x180b, 0x180c, 0x180d, 0x180f:
		return true
	}
	return (r >= 0xfe00 && r <= 0xfe0f) || (r >= 0xe0100 && r <= 0xe01ef) ||
		(r >= 0x1bca0 && r <= 0x1bca3) || (r >= 0x1d173 && r <= 0x1d182)
}

// isASCIIHost reports whether host is pure ASCII (the common case, where
// ToLower is exact and IDNA processing would be a no-op round-trip).
func isASCIIHost(host string) bool {
	for _, c := range []byte(host) {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func (sshServer) Cloud() bool { return false }

// Workdir is a fresh clone per session, so runs on one server never share a checkout.
func (sshServer) Workdir() string { return remote.SessionDir + "/{repo}" }

// Provision only records how to reach the server; it must already accept your key.
func (b sshServer) Provision(_ context.Context, s *session.Session, _ Env) error {
	s.Transport, s.Addr, s.User = session.TransportSSH, b.addr, b.user
	return nil
}

// Status reports whether the server answers over SSH; the run itself is reported by rvm-gauntlet status.
func (sshServer) Status(ctx context.Context, s *session.Session) Status {
	st, _ := (sshServer{}).StatusErr(ctx, s)
	return st
}

// StatusErr is Status with the probe cause, so ls/status name why a
// server reads unknown (refused, timeout, handshake) instead of a bare
// "unknown" indistinguishable from the server never having been asked.
func (sshServer) StatusErr(ctx context.Context, s *session.Session) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	v, err := vm.Probe(ctx, vm.Conn{Transport: s.Transport, ID: s.ID, Addr: s.Addr, User: s.User})
	if err != nil {
		return Unknown, fmt.Errorf("probe %s: %w", s.Addr, err)
	}
	v.Close()
	return Running, nil
}

// Release has nothing to give back: the server is yours.
func (sshServer) Release(context.Context, *session.Session) error { return nil }
