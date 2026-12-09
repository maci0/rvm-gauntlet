package backend

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	neturl "net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/maci0/rvm-gauntlet/internal/ntfy"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

const (
	tailcatVersion = "0.8.0"
	tailcatSHA256  = "46a243659c28249f42702ecad4af136a388d5c8f7a77a7eaaa77f98495d5ba61"
	// ReleaseFile on a cloud VM tells its agent to end the turn; the run script creates it when gauntlet
	// exits, unless the session keeps the VM.
	ReleaseFile = "~/.rvm-release"
	// ConnectedFile on a cloud VM records that rvm-gauntlet reached it. Without it the agent ends its turn
	// orphanAfter past tailcat's start, so an abandoned launch (address lost, or rolled back) does not hold
	// a provider slot: closing the local CLI does not end a remote agy turn.
	ConnectedFile = "~/.rvm-connected"
	// ReadyFile on a cloud VM holds the agent's summary of the dependencies it installed; run.sh waits
	// for it (at most ReadyWait) before starting gauntlet.
	ReadyFile   = "~/.rvm-ready"
	ReadyWait   = 45 * time.Minute
	orphanAfter = 20 * time.Minute
	// MaxMessage bounds --rvm-message: it travels in the provider CLI's argv and the agent's prompt.
	MaxMessage = 4000
)

// AddressTimeout bounds boot, tailcat start and the address report (with its ntfy retries).
// A var so tests can shrink it (like vm.DialRetry).
var AddressTimeout = 10 * time.Minute

// BootWindow is how long a launch that has no address yet may still be waiting
// for one, for cli's soleLaunch (per-repo boot-terminal gating): longer than
// AddressTimeout, so a still-waiting launch still blocks, while an older
// addressless session is a crashed launch. Owned here so the two bounds
// cannot drift apart (cli's copy had to stay manually in step with a literal).
func BootWindow() time.Duration { return AddressTimeout + 5*time.Minute }

// ValidatePubKey is validPubkey with the key's path named on failure, for the
// launch-time check in cli.prepare that rejects a bad public-key line before any
// machine starts. The line validated at launch is derived from the private key
// (vm.FileKeyPubAndErr); doctor also validates a sibling .pub it finds that way.
// (validPubkey stays the prompt-safety gate; this only rewords its error.)
// The path is shown collapsed (~/…) via textbound.DisplayPath: doctor output is
// shareable bug-report text, and a launch refusal (cli.prepare returns this
// error to stderr) must not leak the username-bearing home path either. The
// regeneration hint uses the collapsed form too.
func ValidatePubKey(pubkey, keyPath string) (string, error) {
	key, err := validPubkey(pubkey)
	if err != nil {
		disp := textbound.DisplayPath(keyPath)
		return "", fmt.Errorf("public key %s: %w (regenerate it with ssh-keygen -y -f %s > %s.pub)", disp, err, disp, disp)
	}
	return key, nil
}

// validPubkey parses pubkey as exactly one authorized_keys line (type + base64
// blob + optional comment) and returns only type+blob to embed: the comment
// (usually user@host) is personal data the cloud agent does not need.
// The cloud prompt embeds the result inside a double-quoted shell argument within a single-quoted sh -c script
// the agent is told to run as written, so anything that could break out of
// that quoting (", ', $, backtick, newline, ;) must be rejected here.
func validPubkey(pubkey string) (string, error) {
	// A .pub saved by a Windows editor may carry a UTF-8 BOM; TrimSpace does
	// not remove U+FEFF, so the key type would read as "\ufeffssh-ed25519".
	// Drop one leading BOM (the encoding declaration, not key material).
	pubkey = strings.TrimPrefix(pubkey, "\ufeff")
	// Invalid UTF-8 anywhere (including a discarded comment) is not a key
	// ssh-keygen wrote; reject it rather than passing bytes through.
	if !utf8.ValidString(pubkey) {
		return "", errors.New("invalid SSH public key")
	}
	line := strings.TrimSpace(pubkey)
	if line == "" || strings.ContainsAny(line, "\r\n\"$`\\;|&<>(){}[]!#*?~'") {
		return "", errors.New("invalid SSH public key")
	}
	fields := strings.Fields(line)
	if len(fields) < 2 || len(fields) > 3 {
		return "", errors.New("invalid SSH public key")
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil || len(blob) < 16 {
		return "", errors.New("invalid SSH public key blob")
	}
	switch fields[0] {
	case "ssh-ed25519", "ssh-rsa", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com":
	default:
		return "", fmt.Errorf("unsupported SSH public key type %q", textbound.SingleLine(fields[0]))
	}
	return fields[0] + " " + fields[1], nil
}

// ValidateMessage checks a --rvm-message for the cloud prompt: valid UTF-8, at most MaxMessage bytes,
// and no control characters but newline and tab. It is prose for the agent, never spliced into the
// prompt's shell blocks.
func ValidateMessage(msg string) error {
	if !utf8.ValidString(msg) {
		return errors.New("message is not valid UTF-8")
	}
	if len(msg) > MaxMessage {
		return fmt.Errorf("message is %d bytes, over the %d-byte limit", len(msg), MaxMessage)
	}
	for _, r := range msg {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("message contains control character %U", r)
		}
	}
	return nil
}

// cloudPrompt asks the agent to start a key-only tailcat SSH server, post its address to the ntfy topic
// (retrying: providers share egress IPs that ntfy rate-limits), and hold its turn until released. It says
// plainly who wants the access and why: an unexplained "set up access, no commentary" prompt was refused
// on agy as exposing the VM. It is plain shell text: a base64-encoded command made Grok fail the run
// within seconds.
//
// Step 1 is rerun-safe: an agent that loses its first attempt (interrupted
// after the server started, a second turn re-issuing step 1) must converge,
// not restart tailcat. The download/extract half runs only when ./tailcat
// is absent, and the server starts only when no address is logged yet; a
// rerun over a live server re-posts the logged address instead of
// truncating tc.log with a bind failure and posting an empty one. The
// address post is likewise once per dir: a `posted` marker records the
// address a successful curl delivered, so a live-server rerun skips the
// duplicate ntfy notification entirely; the marker dies with the stale
// dir, so a fresh dir posts again. A rerun
// whose predecessor server died takes a fresh dir and removes the stale
// one (shape-guarded: the link name is in shared /tmp, so only a
// mktemp-shaped target is ever deleted), or every ambiguous-failure rerun
// would accumulate another stale tailcat tree (binary, tarball, log).
// A rerun first stops the dead supervisor's process group, so an orphaned
// tailcat cannot hold the key.
//
// The server outlives a crash: it runs from a key saved with a fixed DERP
// region (tailcat genkey --fixed-region), under a loop that restarts it, so
// the restarted server answers on the address rvm-gauntlet recorded. The
// key is synced right after genkey: without it a VM crash can roll the key
// file back to absent, the next serve mints a fresh key and a fresh
// address, and the session's recorded address points at nobody — the same
// ack-not-durable window UploadCtx/run.sh close for the deploy key and the
// exit-code marker. An ephemeral key gave every start a new address, so a
// tailcat that died mid-run left the VM unreachable for good. tc.pid names
// the loop, which
// setsid makes its process group leader.
//
// Step 2 has the agent install what the repository needs to build and test,
// then follow message (the user's --rvm-message, may be empty), then write
// ReadyFile. Step 1 already posted the address, so rvm-gauntlet connects and
// sets up in parallel; run.sh holds gauntlet back until ReadyFile exists.
func cloudPrompt(ntfyBase, topic, pubkey string, waitS int, message string, noGauntlet bool) (string, error) {
	key, err := validPubkey(pubkey)
	if err != nil {
		return "", err
	}
	block, err := tailcatBlockValidated(ntfyBase, topic, key)
	if err != nil {
		return "", err
	}
	ntfyBase = strings.TrimSuffix(ntfyBase, "/") + "/"
	if message != "" {
		message = "\nAlso do this, which I added for this run:\n" + message + "\n"
	}
	purpose := "to run my code-review tool, gauntlet, on this VM from my own machine over SSH"
	step2 := fmt.Sprintf(`2. Then, only if step 1 succeeded (its last command exited 0), install everything this repository needs to build, lint and test: system packages, the language toolchains at the versions the project pins, and the project's dependencies. Work out what is needed from the repository's README, CONTRIBUTING or AGENTS files, build and package files, and CI workflows. Install the tools system-wide or put them on PATH through ~/.profile, so a new login shell finds them. Do not edit tracked repository files.%s
When done, write a short plain-text summary of what you installed and anything that failed to %s, even if some installs failed. Do not end your turn here: go straight on to step 3.`, message, ReadyFile)
	if noGauntlet {
		purpose = "a general-purpose VM that I can use over SSH"
		step2 = "2. Once SSH is ready, leave the VM available for my use." + message + "\nGo straight on to step 3."
	}
	return fmt.Sprintf(`I own this cloud workspace and want %[1]s, using rvm-gauntlet (https://github.com/maci0/rvm-gauntlet). Please do these three steps in order. Ending your turn before step 3 prints RELEASE shuts this VM down and loses my run, so finishing the installs or writing the summary is not the end of the task.
1. Start an SSH server for me with tailcat, Tailscale's open-source tool (https://github.com/tailscale/tailcat). It accepts only my public key, included below, and connects over an encrypted WireGuard tunnel. The shell block downloads tailcat v%[2]s, checks its SHA-256, saves a server key so the address stays the same, starts the server under a loop that restarts it if it exits, and posts the server's address to my private ntfy.sh topic so my machine can find it. Run this shell block as written:
%[3]s
%[4]s
3. Then keep this turn open. Only if step 1 succeeded, run 'sleep %[5]d; tc_mtime() { stat -c %%Y "$1" 2>/dev/null || stat -f %%m "$1" 2>/dev/null || date +%%s; }; if test -e %[6]s || { test ! -e %[7]s && test $(($(date +%%s) - $(tc_mtime /tmp/tc.log))) -gt %[8]d; }; then echo RELEASE; else echo ok; fi' in the foreground with the longest wait your tool allows. Each time it returns or times out, run it again immediately. It prints RELEASE when my run is finished, or when my machine has not connected within %[9]d minutes; then end your turn. No commentary or reasoning between runs. If step 1 failed, end your turn with its error instead of keeping the turn open.
Do not edit repository files, commit, push, or open a PR.`,
		purpose, tailcatVersion, block, step2, waitS, ReleaseFile, ConnectedFile,
		int(orphanAfter.Seconds()), int(orphanAfter.Minutes())), nil
}

// tailcatBlock is the shell that starts tailcat on a cloud VM and posts its address to topic. Rerunning
// it converges on the running server, and flock serializes concurrent runs, so the boot terminal
// grok's environment starts and the agent's step 1 can both run it.
func tailcatBlock(ntfyBase, topic, pubkey string) (string, error) {
	key, err := validPubkey(pubkey)
	if err != nil {
		return "", err
	}
	return tailcatBlockValidated(ntfyBase, topic, key)
}

// tailcatBlockValidated is tailcatBlock for callers that already hold the
// validPubkey-normalized key (cloudPrompt), so the pubkey parse runs once.
func tailcatBlockValidated(ntfyBase, topic, key string) (string, error) {
	// ntfyBase and topic are spliced unquoted into the shell block
	// (curl ... %[4]s%[5]s), so any shell metacharacter, whitespace or
	// newline in them is command injection on the VM, and a topic with
	// / ? # would reshape the URL. The production base is the
	// https://ntfy.sh/ constant and the topic is NewTopicFrom's shape;
	// validate both here so a config/env-driven base or a direct caller
	// cannot smuggle shell syntax past validPubkey's gate. Tests use http
	// loopback bases (srv.URL): http is allowed only for loopback hosts.
	if err := validPromptBase(ntfyBase); err != nil {
		return "", err
	}
	if !validPromptTopic(topic) {
		return "", errors.New("invalid ntfy topic for cloud prompt")
	}
	ntfyBase = strings.TrimSuffix(ntfyBase, "/") + "/"
	return fmt.Sprintf(`exec 9>"/tmp/rvm-tailcat-%[5]s.lock"; { flock -w 120 9 || true; } 2>/dev/null; tc_addr() { grep -o 'tc[A-Za-z0-9_-]\{40,\}' "$1/tc.log" 2>/dev/null | head -n 1; }; tc_link="/tmp/rvm-tailcat-%[5]s.current"; tc_pid=$(cat "$tc_link/tc.pid" 2>/dev/null || true); if [ -L "$tc_link" ] && [ -n "$tc_pid" ] && kill -0 "$tc_pid" 2>/dev/null && ! ps -o stat= -p "$tc_pid" 2>/dev/null | grep -q Z && [ -n "$(tc_addr "$tc_link")" ]; then tc_dir=$(readlink "$tc_link"); else [ -z "$tc_pid" ] || kill -0 "$tc_pid" 2>/dev/null || kill -TERM -"$tc_pid" 2>/dev/null; old_dir=$(readlink "$tc_link" 2>/dev/null || true); tc_dir=$(mktemp -d /tmp/rvm-tailcat-XXXXXX) && ln -sfn "$tc_dir" "$tc_link" && case "$old_dir" in /tmp/rvm-tailcat-??????) rm -rf "$old_dir";; esac; fi && cd "$tc_dir" && { [ -x ./tailcat ] || { curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 60 -o tc.tgz https://github.com/tailscale/tailcat/releases/download/v%[1]s/tailcat_%[1]s_linux_amd64.tar.gz && echo "%[2]s  tc.tgz" | { if command -v sha256sum >/dev/null; then sha256sum -c -; else shasum -a 256 -c -; fi; } && tar -xzf tc.tgz tailcat; }; } && { [ -s tc.private.json ] || { ./tailcat genkey --key="$tc_dir/tc.private.json" --fixed-region > /dev/null 2>&1 && sync; }; } && ln -sfn "$tc_dir/tc.log" "/tmp/tc.log" && { [ -n "$(tc_addr "$tc_dir")" ] || (setsid nohup sh -c 'while :; do ./tailcat serve --key="$PWD/tc.private.json" --ssh-authorized-keys="%[3]s" ssh; sleep 3; done' >> "$tc_dir/tc.log" 2>&1 < /dev/null 9>&- & echo $! > "$tc_dir/tc.pid"); } && i=0 && while [ $i -lt 30 ]; do [ -n "$(tc_addr "$tc_dir")" ] && break; sleep 1; i=$((i + 1)); done && [ -n "$(tc_addr "$tc_dir")" ] && { [ "$(cat "$tc_dir/posted" 2>/dev/null)" = "$(tc_addr "$tc_dir")" ] || { for i in 1 2 3 4 5 6 7 8; do curl -fsS -m 20 -o /dev/null -d "tailcat=$(tc_addr "$tc_dir")" %[4]s%[5]s && { printf '%%s' "$(tc_addr "$tc_dir")" > "$tc_dir/posted"; break; }; sleep $((i * 3 + 15)); done; }; } && [ "$(cat "$tc_dir/posted" 2>/dev/null)" = "$(tc_addr "$tc_dir")" ]; tc_rc=$?; exec 9>&-; [ "$tc_rc" -eq 0 ]`, tailcatVersion, tailcatSHA256, key, ntfyBase, topic), nil
}

// validPromptBase reports whether base may be spliced into the cloud
// prompt's shell block: an absolute URL with no userinfo, query, fragment
// or shell-breaking characters, https (http only to loopback, for tests).
func validPromptBase(base string) error {
	if base == "" || !utf8.ValidString(base) || strings.ContainsAny(base, " \t\r\n\"'`$\\;|&<>(){}[]!#*?~^") {
		return errors.New("invalid ntfy base URL for cloud prompt")
	}
	for _, r := range base {
		if r < 0x20 || r == 0x7f {
			return errors.New("invalid ntfy base URL for cloud prompt")
		}
	}
	u, err := neturl.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("invalid ntfy base URL for cloud prompt")
	}
	switch u.Scheme {
	case "https":
	case "http":
		// net/url lowercases the scheme but not the host, so compare the
		// hostname case-folded (ASCII-only: hostnames here are protocol
		// tokens, and strings.ToLower folds e.g. U+212A to k — an
		// ASCII fold refuses the Kelvin spelling instead of aliasing it
		// onto loopback).
		h := asciiLowerHost(u.Hostname())
		if h != "127.0.0.1" && h != "::1" && h != "localhost" {
			return errors.New("invalid ntfy base URL for cloud prompt")
		}
	default:
		return errors.New("invalid ntfy base URL for cloud prompt")
	}
	if u.Path != "" && u.Path != "/" && strings.Contains(u.Path, "..") {
		return errors.New("invalid ntfy base URL for cloud prompt")
	}
	return nil
}

// asciiLowerHost lowercases ASCII letters only: the loopback-host
// comparison above is a protocol-token check, and a Unicode fold
// (strings.ToLower maps U+212A KELVIN SIGN to k) must not alias a
// non-ASCII spelling onto "localhost".
func asciiLowerHost(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// validPromptTopic reports whether topic may be spliced into the cloud
// prompt's shell block as one URL path segment: the shape NewTopicFrom
// produces (rvm- plus hex), plus the short rvm-abc the prompt tests use.
func validPromptTopic(topic string) bool {
	if len(topic) < 5 || len(topic) > 64 || !strings.HasPrefix(topic, "rvm-") {
		return false
	}
	for _, r := range topic[4:] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// provisionCloud is the Provision shared by cloud-agent backends: launch the agent with the prompt, then
// wait for the VM to report its tailcat address, failing early if the agent dies.
func provisionCloud(ctx context.Context, b Backend, s *session.Session, env Env, waitS int,
	launch func(ctx context.Context, s *session.Session, prompt string) error) error {
	// Idempotent rerun: a session that already recorded its agent and
	// address is fully provisioned — a Provision retry after an ambiguous
	// failure must converge on it, not launch a second agent (grok cloud
	// send has no dedup key and counts against the plan limit, orphaning
	// the first VM since s.Agent would name only the newcomer) and not
	// wait on a fresh topic the running agent never posts to. Same guard
	// shape as agy's tmux-name check and grok Release's status-first
	// reconcile; the launchAt guard covers a direct grok launch call.
	if s.Agent != "" && s.Addr != "" {
		return nil
	}
	// Mid-provision rerun (agent recorded, address not yet): the running
	// agent posts to exactly one topic, the one in its launch prompt. Reuse
	// the persisted topic and simply resume the wait — generating a fresh
	// topic here would wait forever on a topic nobody posts to, and (before
	// the agent check below) risk a second launch. The topic is persisted
	// before launch, so a crash between launch and the agent persist below
	// still leaves the session able to name the topic the agent has.
	topic := s.Topic
	if topic == "" {
		topicSrc := env.TopicReader
		if topicSrc == nil {
			topicSrc = rand.Reader
		}
		var err error
		topic, err = ntfy.NewTopicFrom(topicSrc)
		if err != nil {
			return err
		}
		s.Topic = topic
		if env.Persist != nil {
			if err := env.Persist(s); err != nil {
				return fmt.Errorf("record topic: %w", err)
			}
		}
	}
	if s.Agent == "" {
		prompt, err := cloudPrompt(env.Notify.Base, topic, env.PubKey, waitS, env.Message, s.NoGauntlet)
		if err != nil {
			return err
		}
		if err := launch(ctx, s, prompt); err != nil {
			return err
		}
	}
	// Persist the agent id before the long address wait: a kill or crash in that window
	// otherwise orphans a running cloud VM that counts against the plan limit, with no
	// session file naming it for rm/rollback to release.
	if env.Persist != nil {
		if err := env.Persist(s); err != nil {
			return fmt.Errorf("record agent %s: %w", s.Agent, err)
		}
	}
	if env.Log != nil {
		fmt.Fprintf(env.Log, "agent %s started; waiting for its VM\n", s.Agent)
	}
	resumed := false // one re-open per wait: polling must not spam followups
	// lastStatusErr keeps the cause of the latest unreadable status
	// (Unknown): polling tolerates it — an agent that just started may
	// read Unknown transiently — but discarding it left the eventual
	// timeout naming neither the agent nor why its status was unreadable
	// (a dead login reads exactly like a slow VM for the full wait).
	var lastStatusErr error
	alive := func() error {
		st, serr := StatusErrOf(ctx, b, s)
		if serr != nil {
			lastStatusErr = serr
		}
		switch st {
		case Refused:
			return fmt.Errorf("agent %s was refused: the provider's limit of running agents is reached (grok: 10, agy: 15); stop one first", s.Agent)
		case Failed, Stopped:
			return fmt.Errorf("agent %s is %s before its VM came up", s.Agent, st)
		case Finished:
			// The agent ended its turn before posting its address (step 1
			// done, or refused, but no hold): Grok recycles a finished
			// agent's VM, run and all. Re-open the turn once instead of
			// aborting a launch Resume could save. A backend with no
			// Resume, a failed re-open, or a state that moved on fails
			// as before.
			r, ok := b.(interface {
				Resume(context.Context, *session.Session) (bool, error)
			})
			if !ok || resumed {
				return fmt.Errorf("agent %s is %s before its VM came up", s.Agent, st)
			}
			did, err := r.Resume(ctx, s)
			if err != nil {
				return fmt.Errorf("agent %s ended its turn before its VM came up: %w", s.Agent, err)
			}
			resumed = true
			if !did {
				return fmt.Errorf("agent %s is %s before its VM came up", s.Agent, st)
			}
		}
		return nil
	}
	addr, err := env.Notify.WaitAddress(ctx, topic, AddressTimeout, alive)
	if err != nil {
		if lastStatusErr != nil {
			return fmt.Errorf("%w (last status check of agent %s: %w)", err, s.Agent, lastStatusErr)
		}
		return err
	}
	s.Transport, s.Addr, s.User = session.TransportTailcat, addr, ""
	// The topic's one job is done; retaining it would keep the address
	// secret in the session file for no re-execution benefit (the rerun
	// guard above keys on Agent+Addr). Next provision (none: fully
	// provisioned) would mint a fresh one.
	s.Topic = ""
	return nil
}
