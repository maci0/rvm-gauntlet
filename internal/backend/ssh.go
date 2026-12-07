package backend

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/remote"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/vm"
)

// statusTimeout bounds the reachability probe behind ssh's Status.
const statusTimeout = 20 * time.Second

// sshServer is a machine you own, reached over plain SSH and verified against ~/.ssh/known_hosts. It
// needs bash, git, tmux, curl and sha256sum; Zig projects also need jq and xz.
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
	host := spec
	if i := strings.LastIndex(spec, "@"); i >= 0 {
		user, host = spec[:i], spec[i+1:]
		if user == "" {
			return "", "", fmt.Errorf("--rvm-host %q: empty user", spec)
		}
	}
	bracketed := strings.HasPrefix(host, "[")
	port := "22"
	hadPort := false
	if h, p, err := net.SplitHostPort(host); err == nil {
		host, port, hadPort = h, p, true
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return "", "", fmt.Errorf("--rvm-host %q: bad port %q", spec, port)
	}
	if host == "" || strings.ContainsAny(host, " /\t\r\n\v\f") || strings.HasPrefix(host, "-") {
		return "", "", fmt.Errorf("--rvm-host %q: bad host name", spec)
	}
	if strings.ContainsAny(user, " /\t\r\n\v\f") || strings.HasPrefix(user, "-") {
		return "", "", fmt.Errorf("--rvm-host %q: bad user name", spec)
	}
	if bracketed {
		if net.ParseIP(host) == nil {
			return "", "", fmt.Errorf("--rvm-host %q: bad host name", spec)
		}
	} else if !hadPort && strings.Contains(host, ":") {
		// Bare IPv6 and box:22:extra land here; box:ssh is caught by the port check above.
		return "", "", fmt.Errorf("--rvm-host %q: bad port %q", spec, host)
	}
	// Hostnames are case-insensitive (RFC 1035 §2.3.3); known_hosts records the case the
	// user first used, and x/crypto/knownhosts compares the dialled host byte-for-byte,
	// so "EXAMPLE.com" would miss a key recorded for "example.com". Fold to lower case
	// for the host only (never a user name, which is case-sensitive), after stripping
	// one trailing root dot. IP literals contain no letters to fold except IPv6 hex,
	// which is also case-insensitive.
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", "", fmt.Errorf("--rvm-host %q: bad host name", spec)
	}
	if ip := net.ParseIP(host); ip == nil {
		host = strings.ToLower(host)
	} else {
		host = ip.String()
	}
	return user, net.JoinHostPort(host, port), nil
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
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	v, err := vm.Probe(ctx, s)
	if err != nil {
		return Unknown
	}
	v.Close()
	return Running
}

// Release has nothing to give back: the server is yours.
func (sshServer) Release(context.Context, *session.Session) error { return nil }
