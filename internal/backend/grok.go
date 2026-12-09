package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maci0/sortie/internal/retry"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
)

const (
	// grokWaitS is a ~58-minute sleep holding the VM between agent steps. Grok moves a foreground
	// command to the background after ~54 min; cloudPrompt tells the agent to re-run the release
	// check immediately when a sleep returns or times out, so the longer wait is safe.
	grokWaitS = 3500
	// cursorRPC is the Connect endpoint the grok CLI itself calls, authenticated with its own login.
	cursorRPC  = "https://api2.cursor.sh/aiserver.v1.BackgroundComposerService/"
	rpcTimeout = 30 * time.Second
	// maxAgentMessageBytes caps the agent chat message a failed launch quotes.
	maxAgentMessageBytes = 300
)

type grok struct{}

func init() {
	Register("grok", func(map[string]string) (Backend, error) { return grok{}, nil })
}

func (grok) Cloud() bool { return true }

// Workdir: Grok checks the launch repo out at /workspace.
func (grok) Workdir() string { return "/workspace" }

func (g grok) Provision(ctx context.Context, s *session.Session, env Env) error {
	restore := func() {}
	err := provisionCloud(ctx, g, s, env, grokWaitS, func(ctx context.Context, s *session.Session, prompt string) error {
		switch {
		case env.BootTailcat == nil:
		case env.BootTailcat():
			r, err := bootTailcat(ctx, s, env)
			if err != nil {
				if env.Log != nil {
					fmt.Fprintf(env.Log, "warning: tailcat will not start at boot, the agent starts it: %s\n", textbound.SingleLine(textbound.RedactHome(err.Error())))
				}
			} else {
				restore = r
			}
		default:
			// A peer launch's boot terminal would start the peer's tailcat block on this VM and post
			// this VM's address to the peer's topic. Strip it; the peer's agent starts tailcat itself.
			if err := restoreGrokEnv(ctx, "github.com/"+s.Repo, ""); err != nil {
				return fmt.Errorf("remove another launch's boot terminal from the Grok environment: %w", err)
			}
		}
		return g.launch(ctx, s, prompt)
	})
	// The VM has booted once the address is in, and a failed launch boots nothing more of ours.
	restore()
	if err != nil {
		return err
	}
	// After the address, so the provider has already titled the agent from its prompt and does not
	// overwrite this name. A failed rename costs only the label.
	if err := nameAgent(ctx, s); err != nil && env.Log != nil {
		fmt.Fprintf(env.Log, "warning: could not name agent %s: %s\n", s.Agent, textbound.SingleLine(textbound.RedactHome(err.Error())))
	}
	return nil
}

// nameAgent replaces the title Grok generates from the prompt ("Tailcat ssh server") with the run's
// repo, branch and session ID. RenameBackgroundComposer takes the new title in newName; an unknown
// field name is accepted and clears the title.
func nameAgent(ctx context.Context, s *session.Session) error {
	name := fmt.Sprintf("gauntlet %s@%s (%s)", s.Repo, s.Branch, s.ID)
	if !s.Gauntlet() {
		name = fmt.Sprintf("%s VM %s@%s (%s)", s.Profile, s.Repo, s.Branch, s.ID)
	}
	return rpc(ctx, "RenameBackgroundComposer", map[string]string{
		"bcId": s.Agent, "newName": name,
	}, nil)
}

func grokToken() (string, error) {
	home, herr := textbound.HomeDir()
	if herr != nil {
		return "", fmt.Errorf("grok login: home directory: %w", herr)
	}
	f, err := textbound.OpenNoFollowRegular(filepath.Join(home, ".grok", "auth.json"))
	if err != nil {
		return "", fmt.Errorf("grok login: %w", err)
	}
	defer f.Close()
	var auth map[string]struct {
		Key string `json:"key"`
	}
	// auth.json holds only the session entry; cap the decode at 1MiB so a
	// runaway/corrupt file cannot be buffered whole on every rpc call.
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&auth); err != nil {
		return "", fmt.Errorf("grok login in ~/.grok/auth.json: parse: %w", err)
	}
	if auth["cursor::session"].Key == "" {
		return "", errors.New("no grok login in ~/.grok/auth.json; run grok login")
	}
	return auth["cursor::session"].Key, nil
}

// rpcReadOnly marks the Connect methods that are safe to retry: reads may
// re-issue on transient failures, mutations (Archive*) get one attempt, like
// the GitHub client's non-safe methods — a retry after a lost response could
// re-issue a state change whose first outcome is unknown.
var rpcReadOnly = map[string]bool{
	"GetBackgroundComposerInfo":         true,
	"GetBackgroundComposerConversation": true,
	"ListBackgroundComposers":           true,
	"GetPersonalEnvironmentJson":        true,
}

func rpcAttempts(method string) int {
	if rpcReadOnly[method] {
		return retry.Network.Attempts
	}
	return 1
}

// Test seams (mirroring github.apiBase): tests point the client at a local
// server and a fake login instead of ~/.grok/auth.json. rpcBackoffBase is
// the retry wait before the second attempt; a test proving the retry count
// shrinks it to milliseconds instead of burning Network's real 2s+ waits
// (attempt counts stay rpcAttempts-driven either way).
var (
	rpcToken    = grokToken
	rpcEndpoint = cursorRPC
	// rpcHTTPClient returns the process-wide Connect client: one Transport
	// for every rpc call, so keep-alive connections pool and retry attempts
	// reuse them. A fresh &http.Client{Timeout: rpcTimeout} per call (the
	// old default) builds a new Transport each time — its idle connections
	// linger unreachable until the idle timeout, one fresh TCP+TLS+HTTP/2
	// handshake per Status poll in ls, and the bodies that were read to EOF
	// cannot hand their connection to the next call. Tests replace the
	// whole pointer (srv.Client()).
	rpcHTTPClient  = &http.Client{Timeout: rpcTimeout, Transport: &http.Transport{MaxIdleConns: 4, MaxIdleConnsPerHost: 2, IdleConnTimeout: 90 * time.Second}}
	rpcBackoffBase = retry.Network.Base
	// rpcSleep waits between Connect retries; production leaves it nil
	// (retry's real timer). A simulator sets it — mirrored from
	// cli.App.Sleep at wiring — so retry backoff steps virtual time
	// instead of host time, like rpcNow for the Retry-After parse.
	rpcSleep func(ctx context.Context, d time.Duration) error
	// rpcNow supplies the wall clock for HTTP-date Retry-After parsing;
	// production leaves it nil (time.Now in rpcNowTime). A simulator/test
	// sets it so a date-form hint derives a reproducible wait, mirroring
	// github.Client.now. Status/Release carry no Env, so — like rpcToken —
	// this seam is package-level rather than threaded through Backend.
	rpcNow func() time.Time
)

// rpcMu guards rpcSleep/rpcNow: cli.dispatch rewires both per run while
// `ls`/`status` worker goroutines still read them through rpc — an
// unguarded write races those reads (same shape as vm.DialSleep). Writes
// go through SetRPCSleep/SetRPCNow, reads through rpcSleepFn/rpcNowTime;
// tests assign the vars directly before any concurrent reader exists.
var rpcMu sync.Mutex

// rpcNowTime is the rpc clock: the injected rpcNow, else the real wall clock.
func rpcNowTime() time.Time {
	rpcMu.Lock()
	now := rpcNow
	rpcMu.Unlock()
	if now != nil {
		return now()
	}
	return time.Now()
}

func rpcSleepFn() func(ctx context.Context, d time.Duration) error {
	rpcMu.Lock()
	defer rpcMu.Unlock()
	return rpcSleep
}

// SetRPCSleep mirrors cli.App.Sleep into rpcSleep; nil keeps retry's real
// timer. Status/Release carry no Env/App, so cli.dispatch does this once
// per run — the same package-level shape as rpcNow/rpcToken.
func SetRPCSleep(sleep func(ctx context.Context, d time.Duration) error) {
	rpcMu.Lock()
	rpcSleep = sleep
	rpcMu.Unlock()
}

// SetRPCNow mirrors cli.App.Now into rpcNow; nil keeps the real wall clock.
// Like SetRPCSleep, cli.dispatch does this once per run — the same
// package-level shape as SetRPCSleep/rpcToken — so grok's HTTP-date
// Retry-After waits and decided_at stamps derive from the App clock
// (a simulator's seeded instant) instead of the host wall clock.
// Status/Release carry no Env/App and rpc/Status/Release do not receive
// Env.Now explicitly (launchAt receives Env.Now explicitly instead).
func SetRPCNow(now func() time.Time) {
	rpcMu.Lock()
	rpcNow = now
	rpcMu.Unlock()
}

// rpcStatusError is a non-200 Connect response, mirroring github's
// statusError: callers and tests match the numeric Code (errors.As)
// instead of substring-matching the rendered status text, whose wording
// is the peer's, not ours.
type rpcStatusError struct {
	Method string
	Code   int
	Status string // e.g. "404 Not Found"
	Body   string // trimmed response body, already capped by the caller
	// Err is a body read/drain failure, when the snippet was cut short.
	Err error
}

func (e *rpcStatusError) Unwrap() error { return e.Err }

func (e *rpcStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s: %s: %s", e.Method, e.Status, e.Body)
	}
	return fmt.Sprintf("%s: %s", e.Method, e.Status)
}

// rpcClient is rpcHTTPClient with redirects held to the initial host:
// rpc carries the grok login token, and a redirect to another host (or
// an https->http downgrade on the same host) must not carry it off-host
// or in cleartext. Tests point rpcEndpoint at a loopback server, whose
// same-host hops still pass. The shared client is copied, never
// mutated; a test-set CheckRedirect on it still runs first. *blocked is
// set when a hop is rejected, so rpc fails permanently instead of
// retrying a refusal.
func rpcClient(blocked *atomic.Bool) *http.Client {
	base := rpcHTTPClient
	if base == nil {
		base = &http.Client{Timeout: rpcTimeout}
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
			blocked.Store(true)
			return fmt.Errorf("refusing RPC redirect to different host %q", req.URL.Host)
		}
		if first.Scheme == "https" && req.URL.Scheme != "https" {
			blocked.Store(true)
			return fmt.Errorf("refusing RPC redirect downgrade to %q", req.URL.Scheme)
		}
		return nil
	}
	return &hc
}

// rpc invokes an undocumented but CLI-shipped Connect method with the CLI's own login.
func rpc(ctx context.Context, method string, body, out any) error {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var decode func(io.Reader) error
	if out != nil {
		decode = func(r io.Reader) error {
			return json.NewDecoder(r).Decode(out)
		}
	}
	return rpcPayload(ctx, method, "application/json", bodyBytes, decode)
}

func rpcPayload(ctx context.Context, method, contentType string, payload []byte, decode func(io.Reader) error) error {
	token, err := rpcToken()
	if err != nil {
		return err
	}
	var blocked atomic.Bool
	hc := rpcClient(&blocked)
	// Snapshot the test seams once per call: a test reassigns them
	// (defer-restore) while retry attempts here still read them, and a
	// torn read could send an attempt at a stale endpoint or client.
	endpoint, base := rpcEndpoint, rpcBackoffBase
	policy := retry.Network
	policy.Base = base
	policy.Attempts = rpcAttempts(method)
	policy.Sleep = rpcSleepFn()
	return retry.Do(ctx, policy, func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+method, bytes.NewReader(payload))
		if err != nil {
			return retry.Permanent(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Connect-Protocol-Version", "1")
		resp, err := hc.Do(req)
		if err != nil {
			if blocked.Load() {
				return retry.Permanent(err)
			}
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, rerr := textbound.StatusSnippet(resp.Body)
			err := &rpcStatusError{Method: method, Code: resp.StatusCode, Status: resp.Status, Body: body, Err: rerr}
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				return retry.After(err, retry.ParseRetryAfter(resp.Header, rpcNowTime()))
			}
			return retry.Permanent(err)
		}
		if decode == nil {
			textbound.DrainBody(resp.Body) // unread body would close, not pool, this connection
			return nil
		}
		derr := decode(io.LimitReader(resp.Body, 4<<20))
		textbound.DrainBody(resp.Body) // the capped decode stops early; drain the tail for reuse
		return derr
	})
}

func (grok) Status(ctx context.Context, s *session.Session) Status {
	st, _ := (grok{}).StatusErr(ctx, s)
	return st
}

// StatusErr is Status with the RPC cause on Unknown, so ls/status/Release
// can name why the provider could not be read (no login, 401, timeout)
// instead of a bare "unknown" that reads as provider silence.
func (grok) StatusErr(ctx context.Context, s *session.Session) (Status, error) {
	st, _, err := grokStatus(ctx, s)
	return st, err
}

// grokStatus is StatusErr plus whether the agent is paused: Release archives a paused agent, which
// Status reports as Stopped like the states that need no archive.
func grokStatus(ctx context.Context, s *session.Session) (Status, bool, error) {
	var info struct {
		Composer struct {
			Composer struct {
				Status     string `json:"status"`
				IsArchived bool   `json:"isArchived"`
			} `json:"composer"`
		} `json:"composer"`
	}
	if err := rpc(ctx, "GetBackgroundComposerInfo", map[string]string{"bcId": s.Agent}, &info); err != nil {
		return Unknown, false, err
	}
	c := info.Composer.Composer
	return grokStatusOf(s.Agent, c.Status, c.IsArchived)
}

// grokStatusOf maps a provider status to a Status, plus whether the agent is paused.
func grokStatusOf(agent, status string, archived bool) (Status, bool, error) {
	paused := !archived && strings.HasSuffix(status, "_PAUSED")
	switch {
	case archived:
		return Stopped, false, nil
	// QUEUED is a live agent the provider has not started yet: mapping it
	// Unknown would block Release forever (its default fails closed) and
	// strand a queued VM with no handle. PAUSED is the mirror: accepted
	// then suspended, its turn over, so Release archives without asking
	// the provider to resume it first.
	case strings.HasSuffix(status, "_RUNNING"), strings.HasSuffix(status, "_CREATING"),
		strings.HasSuffix(status, "_QUEUED"):
		return Running, false, nil
	case strings.HasSuffix(status, "_ERROR"):
		return Failed, false, nil
	case strings.HasSuffix(status, "_FINISHED"):
		return Finished, false, nil
	case status == "":
		return Unknown, false, fmt.Errorf("grok status for agent %s: provider returned no status", agent)
	case strings.HasSuffix(status, "_COMPLETED"), strings.HasSuffix(status, "_CANCELLED"),
		strings.HasSuffix(status, "_ARCHIVED"), strings.HasSuffix(status, "_SUCCEEDED"),
		strings.HasSuffix(status, "_PAUSED"):
		return Stopped, paused, nil
	}
	// Unrecognized provider status (new enum value, renamed field): fail
	// closed as Unknown, never Stopped. Release treats Stopped as
	// already-released and skips Archive, so mapping an unknown live
	// state to Stopped would strand a running VM with no handle; ls
	// showing unknown for a new terminal state is the safe direction.
	return Unknown, false, fmt.Errorf("grok status for agent %s: unrecognized provider status %q", agent, status)
}

// grokMessage is one chat message: MESSAGE_TYPE_HUMAN (the prompt, follow-ups) or MESSAGE_TYPE_AI.
type grokMessage struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// grokConversation reads an agent's chat messages, oldest first.
func grokConversation(ctx context.Context, agent string) ([]grokMessage, error) {
	var conv struct {
		Conversation []grokMessage `json:"conversation"`
	}
	err := rpc(ctx, "GetBackgroundComposerConversation", map[string]string{"bcId": agent}, &conv)
	return conv.Conversation, err
}

// LastMessage returns the agent's latest non-empty chat message on one line, controls stripped,
// capped at maxAgentMessageBytes. Grok returns no terminal output for the agent's commands, but its
// own words say why it stopped (a refusal, a failed step).
func (grok) LastMessage(ctx context.Context, s *session.Session) (string, error) {
	conv, err := grokConversation(ctx, s.Agent)
	if err != nil {
		return "", err
	}
	for _, m := range slices.Backward(conv) {
		if m.Type == "MESSAGE_TYPE_AI" {
			if t := textbound.TruncateBytes([]byte(textbound.SingleLine(m.Text)), maxAgentMessageBytes); t != "" {
				return t, nil
			}
		}
	}
	return "", nil
}

// holdFollowup is the message Resume sends; the agent still has the launch prompt, so it knows step 3.
const holdFollowup = "My run on this VM is still going. Go back to step 3 now: run its command again and keep this turn open until it prints RELEASE."

// Resume re-opens the turn of an agent that ended it early (Finished), so it holds the VM again;
// Grok recycles a finished agent's VM, run and all. resumed reports whether a follow-up was sent.
// Callers use it only while the run still goes: after the run, step 3 prints RELEASE at once.
//
// The status check and the follow-up POST are one read-modify-write across
// processes: wait and attach poll Resume on independent timers (and an
// operator can run status beside attach), so without serialization two
// callers both read Finished before either POST lands and the agent gets
// the same follow-up twice — a non-idempotent append the provider has no
// deduplication key for. The per-session trust lock (O_EXCL file, stale-break
// for a crashed holder) serializes check-and-send across processes; the
// waiter re-reads status inside the lock, so it sends nothing once the
// first caller's follow-up has flipped the agent to RUNNING. The lock file
// lives in the cache dir beside the per-session log, one per session,
// removed on release. A lost-response send (POST landed, reply dropped)
// reconciles: the RPC error path re-reads status once and, only on a
// proven non-Finished state, adopts the landed follow-up as this call's
// resume instead of erroring into a duplicate send on the next poll.
func (grok) Resume(ctx context.Context, s *session.Session) (resumed bool, err error) {
	if s.Agent == "" {
		return false, nil
	}
	// An unreadable status is a failure the caller warns on, not a silent
	// "not finished": folding a token/RPC error into (false, nil) hid a
	// dead-login resume loop behind silence (resumeAgent warns on err).
	if st, serr := (grok{}).StatusErr(ctx, s); serr != nil {
		return false, fmt.Errorf("check agent %s before resume: %w", s.Agent, serr)
	} else if st != Finished {
		return false, nil
	}
	lockPath, lerr := resumeLockPath(s)
	if lerr != nil {
		return false, lerr
	}
	lock, lerr := acquireTrustLock(lockPath)
	if lerr != nil {
		// Fail soft like the status check above: a lock that cannot be
		// taken (held past lockTimeout) must not error the caller's own
		// work — the next poll retries. (false, nil) claims no resume,
		// exactly like a non-Finished status.
		return false, nil
	}
	defer lock.release()
	// Re-check under the lock: the caller ahead of us may already have
	// sent this turn's follow-up. Propagate an unreadable recheck like
	// the first check above: folding it into (false, nil) via Status
	// hid a transient RPC failure behind a silent "not finished".
	if st, serr := (grok{}).StatusErr(ctx, s); serr != nil {
		return false, fmt.Errorf("recheck agent %s before resume: %w", s.Agent, serr)
	} else if st != Finished {
		return false, nil
	}
	if err := rpc(ctx, "AddAsyncFollowupBackgroundComposer", map[string]string{"bcId": s.Agent, "followup": holdFollowup}, nil); err != nil {
		// Lost-response reconcile: the POST may have landed server-side
		// before its reply was dropped. If a fresh status read proves the
		// agent left Finished, this call's follow-up already landed —
		// adopt it (resumed=true) instead of erroring, because the next
		// poll would re-read Finished (status flip lag) and send a second
		// identical follow-up the provider cannot dedup. Only a proven
		// non-Finished adopts; Finished or unreadable keeps the error.
		if st, serr := (grok{}).StatusErr(ctx, s); serr == nil && st != Finished {
			return true, nil
		}
		return false, fmt.Errorf("resume agent %s: %w", s.Agent, err)
	}
	return true, nil
}

// resumeLockPath names the per-session lock file Resume serializes on, in
// the cache dir that holds the per-session log (agyLog) — one of the few
// local paths a grok session has. s.ID is validated at session load and
// reaches the file name only through that validation.
func resumeLockPath(s *session.Session) (string, error) {
	logPath, err := agyLog(s)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(logPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("resume lock dir %s: %w", textbound.DisplayPath(dir), textbound.RedactFSErr(err))
	}
	return filepath.Join(dir, s.ID+".resume.lock"), nil
}

// Release archives the agent, which ends its run; Grok recycles the VM minutes later (sometimes 40+).
//
// Idempotent: rm/rollback retry Release after any failure, and Archive
// itself is never retried (rpcAttempts=1) because a lost-response archive
// may have landed server-side. So Release first reads status: an already
// stopped/archived agent needs no second archive, and a retry after a
// lost-response 503 adopts the archive that applied instead of issuing
// another. Only a proven live agent is archived: an unreadable status
// (Unknown — provider down, login missing/expired, ctx cancelled) fails
// closed instead of archiving blind and reporting success, because a
// caller that forgets the session on this error path would strand a
// maybe-live agent with no handle. The session survives the error, so
// rm can be retried once the provider answers.
func (grok) Release(ctx context.Context, s *session.Session) error {
	if s.Agent == "" {
		return nil
	}
	st, paused, serr := grokStatus(ctx, s)
	switch {
	case st == Stopped && !paused:
		return nil
	case st == Stopped, st == Running, st == Finished, st == Failed, st == Refused:
		return rpc(ctx, "ArchiveBackgroundComposer", map[string]string{"bcId": s.Agent}, nil)
	default: // Unknown: no proven state; never archive blind.
		// Name the cause: a bare "unreadable" sent the operator to retry
		// blind instead of re-running grok login or awaiting the provider.
		if serr != nil {
			return fmt.Errorf("release agent %s: status unreadable (%w); session kept for retry", s.Agent, serr)
		}
		return fmt.Errorf("release agent %s: status unreadable or unrecognized (provider unreachable, login unavailable, or a new provider state); session kept for retry", s.Agent)
	}
}
