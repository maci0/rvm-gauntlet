// Package vm connects to a session's machine over SSH: carried in-process over tailcat's WireGuard
// tunnel for cloud VMs, or over plain TCP to a server you own.
package vm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tailscale/tailcat"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"

	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/retry"
	"github.com/maci0/sortie/internal/textbound"
)

const dialTimeout = 45 * time.Second

// Transport values on session records. Restated as literals so vm
// imports no session package: a dial needs only these fields, and
// session sits below vm in the layering (session <- vm <- backend <-
// cli). Callers project a session onto Conn; keep the literals in step
// with session's transport constants.
const (
	transportSSH     = "ssh"
	transportTailcat = "tailcat"
)

// Conn is everything a dial needs from a session record. Callers project
// it (cli: vm.Conn{Transport: s.Transport, ID: s.ID, Addr: s.Addr,
// User: s.User}) so vm depends on no session type.
type Conn struct {
	Transport string // transportSSH, transportTailcat, or "" (legacy tailcat)
	ID        string // for the unknown-transport error only
	Addr      string // tailcat address, or host:port for ssh
	User      string // ssh login; empty means the local user name
}

// sshKeyExchanges prefers the hybrid ML-KEM-768/X25519 exchange (harvest-now-
// decrypt-later resistance for key material and machine secrets in transit)
// and falls back through the library's other secure exchanges, so a peer that
// only offers a classical exchange still connects. The supported set is the
// library default reordered PQ-first; unsupported names are ignored by
// x/crypto/ssh, so this stays correct across its versions.
var sshKeyExchanges = []string{ssh.KeyExchangeMLKEM768X25519, ssh.KeyExchangeCurve25519, ssh.KeyExchangeECDHP256, ssh.KeyExchangeECDHP384, ssh.KeyExchangeECDHP521, ssh.KeyExchangeDH14SHA256, ssh.KeyExchangeDH16SHA512, ssh.KeyExchangeDHGEXSHA256}

// Vars, not consts, so tests can shrink them (like DialRetry). keepaliveEvery
// and keepaliveMisses detect a dead connection: it is closed after this many
// unanswered keepalives, so a hung attach turns into a reconnect instead of a frozen terminal.
var (
	keepaliveEvery  = 15 * time.Second
	keepaliveMisses = 3
)

// KeyPath is the SSH key a cloud VM's tailcat server authorizes; its public half goes into the agent
// prompt. For TransportSSH, ssh-agent keys are offered too. Env paths trim only ASCII
// whitespace: TrimSpace would eat a legitimate leading Unicode space (U+00A0 etc.)
// in a path, silently pointing at a different file.
func KeyPath() string {
	if p := strings.Trim(os.Getenv("SORTIE_SSH_KEY"), " \t\r\n"); p != "" {
		return p
	}
	home, err := textbound.HomeDir()
	if err != nil {
		// No home to anchor to (HOME unset, no passwd entry): an empty Join
		// would make the key path cwd-relative and silently pick up a key
		// planted in the launch directory, and a temp-dir anchor would
		// authorize whatever key happens to sit there instead of the
		// operator's default. Anchor under a nonexistent path so every
		// read fails naming the default; KeyPathErr reports the cause.
		home = filepath.Join(os.TempDir(), "sortie-no-home")
	}
	return filepath.Join(home, ".ssh", "id_ed25519")
}

// KeyPathErr reports a set-but-relative SORTIE_SSH_KEY: a relative key path
// resolves against the launch cwd, so the same command from another
// directory would authorize a different (or planted) key. Blank counts
// as unset (the ~/.ssh/id_ed25519 default). KeyPath itself stays total
// for display paths; the key-read sites (fileKeySigner, auth) enforce
// it themselves, and prepare/doctor check it up front.
func KeyPathErr() error {
	if p := strings.Trim(os.Getenv("SORTIE_SSH_KEY"), " \t\r\n"); p != "" {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("path in $SORTIE_SSH_KEY is relative (set an absolute path or unset it)")
		}
		return nil
	}
	if _, err := textbound.HomeDir(); err != nil {
		return fmt.Errorf("no home directory for the default SSH key (set HOME or SORTIE_SSH_KEY to an absolute path)")
	}
	return nil
}

// AgentSockErr reports a set-but-relative SSH_AUTH_SOCK: like
// SORTIE_SSH_KEY, a relative socket resolves against the launch cwd, so
// the same command from another directory would dial a different (or
// planted) agent. Blank counts as unset. auth() itself stays total;
// callers that dial the agent must check this first (doctor folds it
// into its SSH-key line, prepare via HasUsableKey).
func AgentSockErr() error {
	if p := strings.Trim(os.Getenv("SSH_AUTH_SOCK"), " \t\r\n"); p != "" && !filepath.IsAbs(p) {
		return fmt.Errorf("path in $SSH_AUTH_SOCK is relative (set an absolute path or unset it)")
	}
	return nil
}

// redactedFS wraps a filesystem error without its username-bearing path:
// os errors embed the full path ("open /home/<user>/…: no such file"), and
// these errors reach shareable doctor/launch output on stderr.
func redactedFS(err error, disp string) error {
	return fmt.Errorf("%s: %w", disp, textbound.RedactFSErr(err))
}

// HasUsableKey reports whether authFor could offer at least one key for the
// ssh transport: the key file parses as an unencrypted private key, or an
// ssh-agent answers.
func HasUsableKey() error {
	if _, done, err := authFor(transportSSH); err == nil {
		done()
		return nil
	} else {
		return fmt.Errorf("no usable SSH key at %s and no answering ssh-agent (set SORTIE_SSH_KEY, or start ssh-agent with a key): %w", textbound.DisplayPath(KeyPath()), err)
	}
}

// FileKeyPubAndErr derives the public half (the authorized_keys line the
// cloud VM must authorize; the line carries no comment/personal data) and
// the file-key usability in one signer load. Deriving it (never reading
// the sibling .pub) makes a mismatched/unparseable .pub impossible to act
// on silently.
func FileKeyPubAndErr() (pub string, err error) {
	s, serr := fileKeySigner()
	if serr != nil {
		disp := textbound.DisplayPath(KeyPath())
		return "", fmt.Errorf("no usable SSH key file at %s for a cloud VM (the VM authorizes only this key; an ssh-agent is not enough — set SORTIE_SSH_KEY to an unencrypted key): %w", disp, redactedFS(serr, disp))
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.PublicKey()))), nil
}

// fileKeySigner loads only the key file (no agent). Cloud tailcat servers
// authorize exactly this key's public half (see cloudPrompt), so offering
// agent keys there would leak unrelated key material to a disposable VM
// whose address arrived over an unauthenticated channel.
func fileKeySigner() (ssh.Signer, error) {
	if err := KeyPathErr(); err != nil {
		return nil, err
	}
	b, err := readCappedKey(KeyPath())
	if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(b)
}

// maxKeyBytes caps a private-key read: an encrypted key is a few KB, and
// the read runs on every Dial (including every ls status probe), so an
// unbounded ReadFile would buffer a planted/corrupt multi-GB file whole
// before ParsePrivateKey could reject it. 1 MiB is generous headroom.
const maxKeyBytes = 1 << 20

// readCappedKey reads at most maxKeyBytes+1 bytes of path; longer reads
// as an error. The fd closes on every path.
func readCappedKey(path string) ([]byte, error) {
	// No-follow: a symlinked key path must not silently substitute an
	// attacker-planted key (shared $HOME/.ssh or a swapped SORTIE_SSH_KEY
	// target) for the operator's own; ssh(1) likewise refuses a key
	// it cannot prove is a plain file. Regular-file-only, via the
	// shared handle the read then uses.
	f, err := textbound.OpenNoFollowRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxKeyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxKeyBytes {
		return nil, fmt.Errorf("key file larger than %d bytes", maxKeyBytes)
	}
	return b, nil
}

// authFor returns the auth method for a transport and a closer for the
// ssh-agent connection (see auth): file-key-only for tailcat, file key plus
// ssh-agent keys for the operator's own ssh server.
func authFor(transport string) (ssh.AuthMethod, func(), error) {
	switch transport {
	case transportTailcat, "":
		s, err := fileKeySigner()
		if err != nil {
			disp := textbound.DisplayPath(KeyPath())
			return nil, nil, fmt.Errorf("no usable SSH key at %s for the cloud VM (the VM authorizes only this key; an ssh-agent is not enough — set SORTIE_SSH_KEY to an unencrypted key): %w", disp, redactedFS(err, disp))
		}
		return ssh.PublicKeys(s), func() {}, nil
	case transportSSH:
		return auth()
	default:
		return nil, nil, fmt.Errorf("unknown transport")
	}
}

// auth offers the unencrypted key file and every ssh-agent key. A passphrase-protected key file works
// only through the agent. Agent signers sign by talking to the agent over their connection
// (ssh/agent: agentKeyringSigner delegates Sign to the client), so that connection must stay
// open until the handshake that uses them is done: the returned closer closes it, and every
// caller must call it once its Dial finishes. Closing it early — as snapshotting signers and
// shutting the socket would — leaves signers that can only fail with "use of closed network
// connection", and agent-only logins (no usable key file) then never authenticate.
func auth() (ssh.AuthMethod, func(), error) {
	var signers []ssh.Signer
	var reasons []string
	keyPath, disp := KeyPath(), ""
	// disp is resolved lazily (only on the error branches below): the
	// success path pays no UserHomeDir/NFC work for a message it never prints.
	dispPath := func() string {
		if disp == "" {
			disp = textbound.DisplayPath(keyPath)
		}
		return disp
	}
	// A cwd-relative key would be read from wherever the operator launched
	// from (a planted key in that dir, or a different key per cwd): skip
	// the file half like a relative SSH_AUTH_SOCK below — agent keys may
	// still answer, but the file half must never silently come from cwd.
	if err := KeyPathErr(); err != nil {
		reasons = append(reasons, err.Error())
	} else if b, err := readCappedKey(keyPath); err != nil {
		reasons = append(reasons, redactedFS(err, dispPath()).Error())
	} else if s, err := ssh.ParsePrivateKey(b); err == nil {
		signers = append(signers, s)
	} else {
		reasons = append(reasons, fmt.Sprintf("%s: %v", dispPath(), err))
	}
	var closeAgent func()
	if sock := strings.Trim(os.Getenv("SSH_AUTH_SOCK"), " \t\r\n"); sock != "" && !filepath.IsAbs(sock) {
		reasons = append(reasons, "ssh-agent: path in $SSH_AUTH_SOCK is relative (set an absolute path or unset it)")
	} else if sock != "" {
		// Bound the agent call: auth() runs before dial's retry loop, so an
		// agent socket that accepts but never replies would hang every
		// command (doctor's HasUsableKey included) with no timeout anywhere.
		d := net.Dialer{Timeout: dialTimeout}
		if conn, err := d.Dial("unix", sock); err == nil {
			if derr := conn.SetDeadline(time.Now().Add(dialTimeout)); derr != nil {
				reasons = append(reasons, "ssh-agent: "+derr.Error())
				_ = conn.Close()
			} else if more, err := agent.NewClient(conn).Signers(); err == nil {
				// signers stay usable through the handshake; dialTimeout bounds that
				if derr := conn.SetDeadline(time.Time{}); derr != nil {
					reasons = append(reasons, "ssh-agent: "+derr.Error())
					_ = conn.Close()
				} else {
					signers = append(signers, more...)
					closeAgent = func() { _ = conn.Close() }
				}
			} else {
				reasons = append(reasons, "ssh-agent: "+err.Error())
				_ = conn.Close()
			}
		} else {
			reasons = append(reasons, "ssh-agent: "+err.Error())
		}
	}
	if len(signers) == 0 {
		if closeAgent != nil {
			closeAgent()
		}
		return nil, nil, fmt.Errorf("no usable SSH key (%s)", strings.Join(reasons, "; "))
	}
	if closeAgent == nil {
		closeAgent = func() {}
	}
	return ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
		return signers, nil
	}), closeAgent, nil
}

// errHostKey marks a host key that is unknown or does not match known_hosts; never retried.
var errHostKey = errors.New("SSH host key check failed")

// knownHosts verifies server host keys against ~/.ssh/known_hosts, like ssh does (ssh-backend
// sessions only). It also returns the key algorithms recorded for addr: x/crypto reports a recorded
// host that offers another key type as a mismatch, so the handshake must ask only for the recorded types, as OpenSSH does.
func knownHosts(addr string) (ssh.HostKeyCallback, []string, error) {
	home, herr := textbound.HomeDir()
	if herr != nil {
		// Never fall back to a cwd-relative known_hosts: with HOME unset an
		// empty Join would verify host keys against ./.ssh/known_hosts in
		// whatever repo the operator launched from.
		return nil, nil, fmt.Errorf("home directory: %w (set HOME so ~/.ssh/known_hosts can be found)", herr)
	}
	path := filepath.Join(home, ".ssh", "known_hosts")
	dispPath := textbound.DisplayPath(path)
	cb, err := knownhosts.New(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w (connect once with ssh to record the host key)", dispPath, redactedFS(err, dispPath))
	}
	var algos []string
	probe, _ := ssh.NewPublicKey(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)).Public())
	if ke, ok := errors.AsType[*knownhosts.KeyError](cb(addr, &net.TCPAddr{}, probe)); ok {
		for _, k := range ke.Want {
			if k.Key.Type() == ssh.KeyAlgoRSA {
				algos = append(algos, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
			}
			algos = append(algos, k.Key.Type())
		}
	}
	return func(host string, remote net.Addr, key ssh.PublicKey) error {
		err := cb(host, remote, key)
		var ke *knownhosts.KeyError
		if errors.As(err, &ke) && len(ke.Want) == 0 {
			return fmt.Errorf("%w: %s is not in %s; connect once with ssh to check and record it", errHostKey, host, dispPath)
		}
		if errors.As(err, &ke) {
			return fmt.Errorf("%w: MISMATCH for %s in %s: %v", errHostKey, host, dispPath, err)
		}
		return err
	}, algos, nil
}

// tunnel is the part of a tailcat client a VM owns and must release with the connection.
type tunnel interface {
	Close()
}

// VM is a live SSH connection to a session's machine. Close is safe to call concurrently and repeatedly.
type VM struct {
	tc   tunnel // nil for TransportSSH
	ssh  *ssh.Client
	done chan struct{}
	// kaDone closes when the keepalive goroutine exits; nil on hand-built
	// VMs (tests) that never started one. Close joins it so no keepalive
	// goroutine (or its in-flight SendRequest) outlives the VM.
	kaDone chan struct{}
	once   sync.Once
}

// DialRetry is Dial's retry policy; tests shrink it so an unreachable server fails fast.
var DialRetry = retry.Network

// DialSleep, when set, waits between dial retries (threaded into the retry
// policy per call); production leaves it nil (retry's real timer). A
// simulator sets it — mirrored from cli.App.Sleep at wiring via
// SetDialSleep — so dial backoff steps virtual time instead of host time.
// DialRetry's own Sleep, when set, wins over this seam.
var DialSleep func(ctx context.Context, d time.Duration) error

// dialSleepMu guards DialSleep: cli.dispatch rewires it per run while
// keepalive goroutines from earlier dials here still read it — an
// unguarded write there races the keepalive's read (proved under
// `go test -race`). Production writes go through SetDialSleep and reads
// through dialSleepFn; tests may still assign the var directly before
// any concurrent reader exists (like backend's rpcToken seam).
var dialSleepMu sync.Mutex

// SetDialSleep mirrors cli.App.Sleep into DialSleep; nil keeps retry's
// real timer.
func SetDialSleep(sleep func(ctx context.Context, d time.Duration) error) {
	dialSleepMu.Lock()
	DialSleep = sleep
	dialSleepMu.Unlock()
}

func dialSleepFn() func(ctx context.Context, d time.Duration) error {
	dialSleepMu.Lock()
	defer dialSleepMu.Unlock()
	return DialSleep
}

// DialSleepFn returns the current DialSleep seam under the same lock
// dispatch writes through SetDialSleep with — the read side of that
// pair, for callers (tests) outside the package.
func DialSleepFn() func(ctx context.Context, d time.Duration) error {
	return dialSleepFn()
}

// Dial connects to the machine Conn describes, retrying while the network or tunnel comes up.
func Dial(ctx context.Context, s Conn) (*VM, error) {
	p := DialRetry
	if p.Sleep == nil {
		p.Sleep = dialSleepFn()
	}
	return dial(ctx, s, p)
}

// Probe connects to the session's machine with a single attempt, for one-off reachability and state
// checks. The caller owns any repeated polling (wait already polls), so a dead machine is reported
// after one failed dial instead of after the full retry backoff. The explicit
// retry.Policy{Attempts: 1} keeps a test override of DialRetry from silently applying here.
func Probe(ctx context.Context, s Conn) (*VM, error) {
	return dial(ctx, s, retry.Policy{Attempts: 1})
}

func dial(ctx context.Context, s Conn, policy retry.Policy) (*VM, error) {
	am, done, err := authFor(s.Transport)
	if err != nil {
		return nil, err
	}
	defer done() // agent signers need their connection until the handshake below finishes
	// Resolve host-key material once, before the retry loop: knownhosts.New
	// re-reads and re-parses the whole ~/.ssh/known_hosts file, so paying it
	// per attempt (up to retry.Network's 5 tries) is pure repeated I/O.
	var hk ssh.HostKeyCallback
	var algos []string
	if s.Transport == transportSSH {
		var herr error
		hk, algos, herr = knownHosts(s.Addr)
		if herr != nil {
			if errors.Is(herr, errHostKey) {
				return nil, herr
			}
			return nil, fmt.Errorf("machine unreachable (stopped, or not up yet): %w", herr)
		}
	}
	var v *VM
	err = retry.Do(ctx, policy, func() error {
		var err error
		switch s.Transport {
		case transportSSH:
			v, err = dialSSH(ctx, s, am, hk, algos)
		case transportTailcat, "":
			v, err = dialTailcat(ctx, s.Addr, am)
		default:
			err = retry.Permanent(fmt.Errorf("session %s: unknown transport", s.ID))
		}
		return err
	})
	if err != nil {
		if errors.Is(err, errHostKey) || strings.Contains(err.Error(), errHostKey.Error()) {
			return nil, fmt.Errorf("%w: %w", errHostKey, err)
		}
		return nil, fmt.Errorf("machine unreachable (stopped, or not up yet): %w", err)
	}
	return v, nil
}

// sshLoginName strips a Windows domain qualifier: user.Current on
// Windows returns DOMAIN\user (or MACHINE\user), which is not a login
// name on the Linux ssh servers this dials. No-op on POSIX usernames
// (no backslash). UNC-style DOMAIN\MACHINE\user keeps the last component.
func sshLoginName(username string) string {
	if i := strings.LastIndex(username, `\`); i >= 0 {
		return username[i+1:]
	}
	return username
}

func dialSSH(ctx context.Context, s Conn, am ssh.AuthMethod, hk ssh.HostKeyCallback, algos []string) (*VM, error) {
	name := s.User
	if name == "" {
		u, err := user.Current()
		if err != nil {
			return nil, retry.Permanent(err)
		}
		name = sshLoginName(u.Username)
	}
	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return nil, err
	}
	return handshake(conn, s.Addr, nil, &ssh.ClientConfig{
		KeyExchanges: sshKeyExchanges,
		User:         name, Auth: []ssh.AuthMethod{am}, HostKeyCallback: hk, HostKeyAlgorithms: algos,
		Timeout: dialTimeout,
	})
}

type tailTunnel struct {
	c interface {
		Close() error
		DialTCPPort(ctx context.Context, port uint16) (net.Conn, error)
	}
}

func (t tailTunnel) Close() { _ = t.c.Close() }

func dialTailcat(ctx context.Context, addr string, am ssh.AuthMethod) (*VM, error) {
	c := tailcat.NewClient(tailcat.Addr(addr))
	c.Logf = func(string, ...any) {} // the tunnel's debug log is noise here
	tc, dialer := tunnel(tailTunnel{c}), c
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	conn, err := dialer.DialTCPPort(dctx, 22)
	if err != nil {
		tc.Close()
		return nil, err
	}
	// The WireGuard tunnel already authenticated the server by the node key in its tailcat address, so
	// the SSH host key adds nothing; tailcat's own ssh client does the same.
	return handshake(conn, "tailcat", tc, &ssh.ClientConfig{
		KeyExchanges: sshKeyExchanges,
		Auth:         []ssh.AuthMethod{am}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: dialTimeout,
	})
}

func handshake(conn net.Conn, addr string, tc tunnel, cfg *ssh.ClientConfig) (*VM, error) {
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		if tc != nil {
			tc.Close()
		}
		// x/crypto/ssh may flatten the callback error into text, so match both ways
		if errors.Is(err, errHostKey) || strings.Contains(err.Error(), errHostKey.Error()) {
			return nil, retry.Permanent(err)
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			// the server does not accept these keys; retrying will not change that
			return nil, retry.Permanent(fmt.Errorf("SSH keys rejected (%s, ssh-agent): %w", textbound.DisplayPath(KeyPath()), err))
		}
		return nil, fmt.Errorf("SSH handshake: %w", err)
	}
	v := &VM{tc: tc, ssh: ssh.NewClient(cc, chans, reqs), done: make(chan struct{}), kaDone: make(chan struct{})}
	go v.keepalive()
	return v, nil
}
func (v *VM) keepalive() {
	if v.kaDone != nil {
		defer close(v.kaDone)
	}
	// Snapshot the test-shrinkable cadence once: these are package vars a
	// test reassigns (with defer-restore) while this goroutine still
	// runs, so reading them per tick races. One connection keeps one
	// cadence for its life — exactly what those tests assume.
	every, maxMisses := keepaliveEvery, keepaliveMisses
	var tick <-chan time.Time
	sleepFn := dialSleepFn()
	if sleepFn == nil {
		tk := time.NewTicker(every)
		defer tk.Stop()
		tick = tk.C
	}
	// Virtual-mode helper sleeps run on sleepCtx, cancelled when this
	// goroutine exits (Close's teardown, or the miss path's own return):
	// the helpers are raced against done and otherwise abandoned mid-sleep,
	// so a Background ctx would leave one goroutine per abandoned wait
	// parked until its full virtual wait fires — a leak per Close in a
	// simulator stepping many connections. Production retry.Sleep
	// honours ctx, so cancellation ends the helper with the connection.
	var sleepCtx context.Context = context.Background()
	if sleepFn != nil {
		var cancel context.CancelFunc
		sleepCtx, cancel = context.WithCancel(sleepCtx)
		defer cancel()
	}
	misses := 0
	for {
		if sleepFn != nil {
			// Virtual cadence: a simulator steps keepalive time through
			// DialSleep (mirrored from cli.App.Sleep) instead of the host
			// ticker, so the miss-count teardown replays by count, not
			// wall-clock arrival. The sleep runs on its own goroutine so
			// Close (done) still interrupts a blocking injected wait.
			waited := make(chan struct{})
			go func() {
				_ = sleepFn(sleepCtx, every)
				close(waited)
			}()
			select {
			case <-v.done:
				return
			case <-waited:
			}
		} else {
			select {
			case <-v.done:
				return
			case <-tick:
			}
		}
		reply := make(chan error, 1)
		go func() {
			_, _, err := v.ssh.SendRequest("keepalive@openssh.com", true, nil)
			reply <- err
		}()
		// Per-iteration timer, stopped on every exit: time.After here would
		// leave a live runtime timer per keepalive until it fires even when
		// the reply arrives first (long-lived attach: one per 15s). Select
		// on kt.C directly: a forwarder goroutine bridging it to struct{}
		// would block forever once the timer is stopped before firing,
		// leaking one goroutine per successful keepalive. In virtual mode
		// the same bound is a DialSleep wait raced against the reply, so a
		// hung peer times out on simulated time too.
		var kt *time.Timer
		var timeout <-chan time.Time
		// tickCancel ends this iteration's virtual timeout helper when the
		// reply wins, not only at goroutine exit: without it every
		// successful keepalive leaves one helper parked in its leftover
		// virtual wait (bounded only by sleepCtx at exit).
		var tickCancel context.CancelFunc
		if sleepFn == nil {
			kt = time.NewTimer(every)
			timeout = kt.C
			tickCancel = func() {}
		} else {
			timedOut := make(chan time.Time)
			tctx, tcancel := context.WithCancel(sleepCtx)
			tickCancel = tcancel
			go func() {
				_ = sleepFn(tctx, every)
				close(timedOut) // value never read; both timeout channels only gate the select
			}()
			timeout = timedOut
		}
		select {
		case <-v.done: // Close while a keepalive is in flight: exit with the SSH conn, do not linger
			if kt != nil {
				kt.Stop()
			}
			tickCancel()
			return
		case err := <-reply:
			if kt != nil {
				kt.Stop()
			}
			tickCancel()
			if err == nil {
				misses = 0
				continue
			}
		case <-timeout:
			tickCancel()
		}
		if misses++; misses >= maxMisses {
			// Teardown only, not Close: Close joins this goroutine, and a
			// goroutine joining itself deadlocks. Returning here closes
			// kaDone (deferred above), releasing any external Close join.
			// Via once: a racing Close's once.Do(teardown) must not close
			// done a second time (virtual cadence makes the race certain).
			v.once.Do(v.teardown)
			return
		}
	}
}

// teardown ends the connection and the tunnel, without joining the
// keepalive goroutine. It is the sync.Once body shared by Close and the
// keepalive's own miss path (which cannot join itself).
func (v *VM) teardown() {
	close(v.done)
	v.ssh.Close()
	if v.tc != nil {
		v.tc.Close()
	}
}

// Close ends the connection and the tunnel, then joins the keepalive
// goroutine: an unjoined keepalive SendRequest blocked on a dead peer would
// otherwise linger (holding the VM and its ssh.Client) past Close, one per
// closed connection. The join cannot deadlock: done is closed and
// ssh.Close unblocks any in-flight SendRequest before the join, and the
// keepalive's miss path calls teardown (not Close) then returns, closing
// kaDone. A Close racing that miss path runs teardown via once first, then
// joins the returning goroutine.
func (v *VM) Close() {
	v.once.Do(v.teardown)
	if v.kaDone != nil {
		<-v.kaDone
	}
}

// runCtxTimeout bounds the internal deadline OutputCtx and UploadCtx add to their caller's ctx, so a silent peer cannot pin the session forever.
const runCtxTimeout = 2 * time.Minute

// boundedRunBytes caps one captured remote run (stdout+stderr share the budget, like a pipe would).
const boundedRunBytes = 32 << 20

// byteBudget is a shared remaining-bytes counter: x/crypto/ssh copies stdout
// and stderr from separate goroutines, so the shared budget must be atomic
// (a plain *int64 raced, losing updates and overrunning the cap).
type byteBudget struct{ rem atomic.Int64 }

func (b *byteBudget) take(n int) int {
	for {
		rem := b.rem.Load()
		if rem <= 0 {
			return 0
		}
		allowed := min(int(rem), n)
		if b.rem.CompareAndSwap(rem, rem-int64(allowed)) {
			return allowed
		}
	}
}

type cappedWriter struct {
	w      io.Writer
	budget *byteBudget
	// overflow, when non-nil, is set once the shared budget refuses bytes:
	// the ssh copy surfaces only a generic short-write error, so callers
	// check this to name the cap instead of a bare "short write".
	overflow *atomic.Bool
}

func (c cappedWriter) Write(p []byte) (int, error) {
	n := c.budget.take(len(p))
	if n < len(p) && c.overflow != nil {
		c.overflow.Store(true)
	}
	allowed := p[:n]
	written, err := c.w.Write(allowed)
	if refund := len(allowed) - written; refund > 0 {
		// Hand back bytes the sink did not accept (short write/error).
		for {
			rem := c.budget.rem.Load()
			if c.budget.rem.CompareAndSwap(rem, rem+int64(refund)) {
				break
			}
		}
	}
	if err == nil && len(allowed) > written {
		err = io.ErrShortWrite
	}
	// Report what the sink accepted, per the io.Writer contract: a
	// caller (io.Copy) that sees len(allowed) here would believe the
	// refused bytes were consumed and drop them silently.
	return written, err
}

// runCtx runs cmd through the remote login shell. SSH sessions have no context: cancelling ctx
// closes the whole connection (v.Close), the only teardown that unblocks a Run whose peer ignores
// a channel close. ctx callers therefore own a connection per bounded run — every such caller here
// Dial/Probes per operation already — and must not reuse v after a cancelled run.
func (v *VM) runCtx(ctx context.Context, cmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := v.ssh.NewSession()
	if err != nil {
		return err
	}
	defer s.Close()
	stop := context.AfterFunc(ctx, func() { v.Close() })
	defer stop()
	s.Stdin, s.Stdout, s.Stderr = stdin, stdout, stderr
	err = s.Run(cmd)
	if ctx.Err() != nil {
		if err != nil {
			return errors.Join(err, ctx.Err())
		}
		return ctx.Err()
	}
	return err
}

// RunCtx runs cmd through the remote login shell, bounded by ctx: cancelling ctx closes
// the session and unblocks the run.
func (v *VM) RunCtx(ctx context.Context, cmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	return v.runCtx(ctx, cmd, stdin, stdout, stderr)
}

// OutputCtx runs cmd bounded by ctx and by boundedRunBytes of captured output, returning
// stdout with the trailing newline removed (TrimSpace would strip a legitimate leading or
// trailing space from values such as a git tree-ish line, and hide a leading-space path).
func (v *VM) OutputCtx(ctx context.Context, cmd string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, runCtxTimeout)
	defer cancel()
	budget := &byteBudget{}
	budget.rem.Store(boundedRunBytes)
	var overflow atomic.Bool
	var out, errb bytes.Buffer
	if err := v.runCtx(ctx, cmd, nil, cappedWriter{w: &out, budget: budget, overflow: &overflow}, cappedWriter{w: &errb, budget: budget, overflow: &overflow}); err != nil {
		// The command text itself is dropped: callers embed paths (workdir,
		// ~/.sortie/ID) and args in it, and the error reaches shareable
		// stderr/bug reports. Remote stderr gets $HOME collapsed like
		// every other shareable snippet (gitrepo.GitCtx).
		snip := textbound.RedactHome(textbound.Snippet(errb.String()))
		if overflow.Load() {
			return "", fmt.Errorf("output exceeds %d byte limit: %w: %s", boundedRunBytes, err, snip)
		}
		return "", fmt.Errorf("%w: %s", err, snip)
	}
	// Trim one trailing line ending: LF, or CRLF from a remote whose shell
	// echoes CRLF (e.g. a login shell on a Windows-backed host). Values
	// compared by callers ("present"/"gone", "exited N") must not keep the CR.
	s := strings.TrimSuffix(out.String(), "\n")
	return strings.TrimSuffix(s, "\r"), nil
}

// UploadCtx writes r to path on the machine with the given mode, creating parent directories,
// bounded by ctx. path may start with ~/; it is shell-quoted here (remote.Path), so callers
// must pass the raw path, never a quoted one.
func (v *VM) UploadCtx(ctx context.Context, path string, mode os.FileMode, r io.Reader) error {
	ctx, cancel := context.WithTimeout(ctx, runCtxTimeout)
	defer cancel()
	q := remote.Path(path)
	// Unique temp per call: a fixed .sortie-tmp sibling lets two uploads to the
	// same destination (a retried install, a double-launched sortie)
	// share one file offset — interleaved writes corrupt both, and one
	// upload's mv/cleanup steals the other's bytes. With a unique temp each
	// upload is whole and the final mv wins atomically, so a rerun converges
	// on one complete file. The random suffix is generated here, not on the
	// machine, so the shell command stays a single quoted path.
	rawTmp, err := uploadTempPath(path)
	if err != nil {
		return err
	}
	tmp := remote.Path(rawTmp)
	cmd := uploadCmd(q, tmp, mode)
	budget := &byteBudget{}
	budget.rem.Store(boundedRunBytes)
	var errb bytes.Buffer
	if err := v.runCtx(ctx, cmd, r, io.Discard, cappedWriter{w: &errb, budget: budget}); err != nil {
		// A failed upload (broken pipe mid-cat, chmod/mv failure) otherwise leaves the
		// temp sibling behind on the machine, accumulating in the session dir.
		// Surface a failed cleanup too: destroying the evidence of it would
		// claim only the upload failed while the temp silently remains.
		// Use a fresh background context: ctx may already be expired, which
		// is often why the upload failed, and RunCtx on it would fail at
		// once. Bounded by runCtxTimeout so a hung rm cannot pin the caller
		// forever (RunCtx with Background had no deadline at all).
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), runCtxTimeout)
		cerr := v.RunCtx(cleanupCtx, "rm -f "+tmp, nil, io.Discard, io.Discard)
		cleanupCancel()
		snip := textbound.RedactHome(textbound.Snippet(errb.String()))
		if cerr != nil {
			return fmt.Errorf("upload %s: %w: %s (also: remove temp upload %s: %w)", textbound.DisplayPath(path), err, snip, textbound.DisplayPath(rawTmp), cerr)
		}
		return fmt.Errorf("upload %s: %w: %s", textbound.DisplayPath(path), err, snip)
	}
	return nil
}

// uploadCmd is the remote half of UploadCtx: stage to a unique temp,
// chmod, fsync the staged file, rename over the destination, then fsync
// the destination directory. The syncs make a successful upload durable —
// the deploy key, microagent config, and binaries setup.sh execs must
// not ack and then roll back to absent or short on a VM crash/power loss
// (local publishers all fsync; uploads were the one ack-not-durable
// window left). The rename falls back to cp when mv is unavailable or
// refused cross-filesystem (temp and destination share a sibling dir, so
// mv should be atomic; cp keeps the upload whole-or-fail on odd hosts).
// A host with no sync mechanism at all fails the upload loudly via the
// && chain instead of acking, and the caller then removes the temp.
func uploadCmd(q, tmp string, mode os.FileMode) string {
	// Sync each file, then its directory (the rename's durability entry),
	// via a runtime fallback chain instead of bare `sync`: some minimal
	// or cross-platform shells lack sync(1) or reject a file operand, and
	// a bare `sync` there fails an otherwise-good upload (caller removes
	// the staged temp, launch rolls back). Chain: GNU/BSD sync (file
	// operand where supported, whole-system where not), then python3
	// fsync, then perl IO::Handle sync. The last resort fails the chain
	// loudly rather than acking a non-durable file. Each syncdir target
	// comes from the already-quoted path via dirname here, never spliced.
	return fmt.Sprintf(`umask 077 && mkdir -p "$(dirname %[1]s)" && cat > %[2]s && chmod %[3]o %[2]s && `+
		`(sync %[2]s 2>/dev/null || sync 2>/dev/null || python3 -c "import os,sys; fd=os.open(sys.argv[1],os.O_RDONLY); os.fsync(fd); os.close(fd)" %[2]s || perl -e 'open(F, $ARGV[0]) or exit 1; F->sync()' %[2]s) && `+
		`mv -f %[2]s %[1]s 2>/dev/null || cp %[2]s %[1]s && `+
		`(sync "$(dirname %[1]s)" 2>/dev/null || sync 2>/dev/null || python3 -c "import os,sys; fd=os.open(sys.argv[1],os.O_RDONLY); os.fsync(fd); os.close(fd)" "$(dirname %[1]s)" || perl -e 'open(F, $ARGV[0]) or exit 1; F->sync()' "$(dirname %[1]s)")`, q, tmp, mode)
}

// uploadTempPath returns a per-call unique sibling of path for UploadCtx's
// temp file (just below). Retention is per-call: the file exists only during the upload
// (renamed on success, removed on failure), so duplicates cannot accumulate
// unbounded — at most one temp per in-flight upload.
func uploadTempPath(path string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("upload temp for %s: %w", textbound.DisplayPath(path), err)
	}
	return path + ".sortie-upload-" + hex.EncodeToString(b[:]), nil
}

// sha256Cmd verifies a remote file with whichever tool the machine has: GNU sha256sum
// (Linux) or BSD shasum -a 256 (stock macOS, which has no sha256sum).
func sha256Cmd(path string) string {
	q := remote.Path(path)
	return "if command -v sha256sum >/dev/null; then sha256sum " + q + "; else shasum -a 256 " + q + "; fi"
}

// UploadVerifiedCtx uploads a local file and checks its SHA-256 on the machine, bounded by ctx.
func (v *VM) UploadVerifiedCtx(ctx context.Context, local, dst string, mode os.FileMode, sum string) error {
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := v.UploadCtx(ctx, dst, mode, f); err != nil {
		return err
	}
	got, err := v.OutputCtx(ctx, sha256Cmd(dst))
	if err != nil {
		return err
	}
	if fields := strings.Fields(got); len(fields) == 0 || fields[0] != sum {
		return fmt.Errorf("upload %s: checksum mismatch on the machine", textbound.DisplayPath(dst))
	}
	return nil
}

// ErrLost means the connection dropped while an interactive command ran; reconnecting may resume.
var ErrLost = errors.New("connection to the VM lost")

// hasBadTermChars reports whether s cannot be a terminfo name: invalid
// UTF-8, any control or invisible format rune (textbound.HasControl, the
// one home for that rule — a TERM carrying a bidi/format rune is no more a
// terminfo name than one carrying a control), or any whitespace rune.
// Whitespace is the full Unicode set (unicode.IsSpace), not just ASCII
// space/tab/CR/LF: the help promise is "containing whitespace/controls",
// and a TERM like "xterm<NBSP>foo" is no more a terminfo name than
// "xterm foo" — sending it verbatim only fails the pty request with a
// cryptic remote error.
func hasBadTermChars(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	// unicode.IsSpace covers NBSP/U+202F/U+3000/U+0085 etc. that
	// ContainsAny(" \t\r\n") at the call site misses: a TERM with an
	// interior Unicode space ("vt<U+00A0>100") is not a terminfo
	// name and must fall back like the ASCII-space spelling.
	if textbound.HasControl(s) {
		return true
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// Interactive runs cmd on a remote PTY wired to this terminal in raw mode, forwarding resizes. It returns
// nil only when the remote command exits 0 (a tmux detach included); a nonzero remote exit is
// returned as *ssh.ExitError so callers map it to their own exit status, and ErrLost when the
// connection drops. ctx ending (Ctrl-C/SIGTERM, or the Attach caller's cancel) closes the
// connection like runCtx, so a hung peer cannot pin the interactive session after the operator
// asked to leave: the returned error wraps ctx.Err() (Main maps it to 130) instead of ErrLost.
func (v *VM) Interactive(ctx context.Context, cmd string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("stdin is not a terminal")
	}
	s, err := v.ssh.NewSession()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrLost, err)
	}
	defer s.Close()
	w, h, err := term.GetSize(fd)
	if err != nil {
		w, h = 80, 24
	}
	// A padded TERM would otherwise request a pty type no terminfo names;
	// TrimEnvToken also drops a leading BOM and Unicode-space padding. A
	// TERM with whitespace or controls inside is not a terminfo name
	// either; sending it verbatim fails the pty request with a cryptic
	// remote error, so fall back to the documented default instead.
	termName := textbound.TrimEnvToken(os.Getenv("TERM"))
	if termName == "" || hasBadTermChars(termName) {
		termName = "xterm-256color"
	}
	if err := s.RequestPty(termName, h, w, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		return err
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer term.Restore(fd, old) // nothing useful to do if restoring fails at exit
	winch, stopWinch := winchSignal()
	done := make(chan struct{})
	// Join the resize goroutine before returning: it calls s.WindowChange
	// on this session, and deferred s.Close()/term.Restore run at return —
	// an unjoined goroutine could fire after those (on a closed session,
	// or racing the next Interactive's raw-mode window) and linger across
	// Attach's reconnect loop.
	winchDone := make(chan struct{})
	defer func() { stopWinch(); close(done); <-winchDone }()
	go func() {
		defer close(winchDone)
		for {
			select {
			case <-done:
				return
			case <-winch:
				if w, h, err := term.GetSize(fd); err == nil {
					_ = s.WindowChange(h, w) // a failed resize keeps the old size; not worth aborting for
				}
			}
		}
	}()
	s.Stdin, s.Stdout, s.Stderr = os.Stdin, os.Stdout, os.Stderr
	stop := context.AfterFunc(ctx, func() { v.Close() })
	err = s.Run(cmd)
	stop()
	if cerr := ctx.Err(); cerr != nil {
		if err != nil {
			return errors.Join(err, cerr)
		}
		return cerr
	}
	var exit *ssh.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit):
		return exit // remote command ended nonzero; preserve its status for the caller
	default:
		return fmt.Errorf("%w: %w", ErrLost, err)
	}
}

// attachWait pauses one second between reconnect attempts. DialSleep
// (mirrored from cli.App.Sleep at wiring) steps it on virtual time when
// set; nil keeps the real timer. DialRetry's own Sleep does not apply
// here: Attach's pause has no retry policy, only this loop's.
func attachWait(ctx context.Context) error {
	if sleepFn := dialSleepFn(); sleepFn != nil {
		return sleepFn(ctx, time.Second)
	}
	return retry.Sleep(ctx, time.Second)
}

// Attach runs cmd interactively and reconnects while the connection keeps dropping, so a flaky network
// behaves like a slow one. reconnecting is called before each new attempt. A nonzero remote exit
// (*ssh.ExitError from Interactive) is returned as-is, not retried: the command ended.
func Attach(ctx context.Context, s Conn, cmd string, reconnecting func(err error)) error {
	for {
		v, err := Dial(ctx, s)
		if err != nil {
			return err
		}
		err = v.Interactive(ctx, cmd)
		v.Close()
		if _, ok := errors.AsType[*ssh.ExitError](err); ok {
			return err
		}
		if !errors.Is(err, ErrLost) {
			return err
		}
		reconnecting(err)
		if werr := attachWait(ctx); werr != nil {
			if ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
			return errors.Join(err, werr)
		}
	}
}
