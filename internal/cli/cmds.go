package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/execctx"
	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/gitrepo"
	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

const (
	// probeTimeout bounds one reachability or state check in ls, status, wait, rm and doctor.
	probeTimeout = time.Minute
	// pullTimeout bounds the bundle stream in pull: a stalled machine must not
	// pin the fetch forever when the operator has not cancelled.
	pullTimeout = 15 * time.Minute
	// waitInterval is wait's default poll period; each poll is one short SSH command.
	waitInterval = time.Minute
	// waitMisses is how many polls in a row may fail before wait gives up on the machine.
	waitMisses = 5
	// resumeEvery is how often attach checks that a cloud agent still holds its VM.
	resumeEvery = 2 * time.Minute
	// listProbes caps concurrent Status probes (and probe workers) in ls.
	listProbes = 8
	// versionProbeTimeout bounds ls's read of the versions installed on one running machine;
	// a machine that does not answer in time keeps the versions it last reported.
	versionProbeTimeout = 20 * time.Second
	// maxBundleBytes caps one pull bundle streamed to a temp file: a compromised
	// or runaway machine must not fill the local disk without bound. Deliberate
	// ceiling (upgrade path: raise only with a reason a run's new commits could
	// legitimately exceed it); pull bundles work since the run's base commit.
	maxBundleBytes = 2 << 30
	// maxLogBytes caps the run log salvaged on rm: gauntlet output is text
	// lines for a human, so a runaway remote must not fill the local disk
	// unbounded via `cat run.log`. Deliberate ceiling, same upgrade
	// path as maxBundleBytes.
	maxLogBytes = 256 << 20
	// maxDrainCheckLines bounds the remote git-log listing rm's work check
	// buffers before asking which commits are local: OutputCtx already
	// caps total bytes (32 MiB), but each line spawns a local batch-check
	// entry and rides in the .dropped evidence. A runaway branch history
	// must not turn one rm into unbounded transfer + a giant evidence
	// file. Over the cap the check fails closed as "unchecked" (the
	// existing --force evidence path), never as a truncated list passed
	// off as complete.
	maxDrainCheckLines = 4096
)

// cappedFile counts bytes written and fails once limit is exceeded, so a
// streamed bundle stops instead of growing the temp file without bound.
type cappedFile struct {
	f     *os.File
	limit int64
	n     int64
}

func (c *cappedFile) Write(p []byte) (int, error) {
	if c.n+int64(len(p)) > c.limit {
		return 0, fmt.Errorf("bundle exceeds %d bytes", c.limit)
	}
	n, err := c.f.Write(p)
	c.n += int64(n)
	return n, err
}

// attach joins the run's tmux session, reconnecting while the connection drops. The machine may lack
// terminfo for this terminal (dumb, kitty, ghostty), so TERM falls back to xterm-256color there.
// connOf projects a session onto the dial fields vm needs; vm imports
// no session package (session sits below vm), so every cli dial goes
// through here.
func connOf(s *session.Session) vm.Conn {
	return vm.Conn{Transport: s.Transport, ID: s.ID, Addr: s.Addr, User: s.User}
}

func (a *App) attach(ctx context.Context, s *session.Session) error {
	if !s.Runs() {
		return a.sshShell(ctx, s, "")
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return withKind(kindTTYRequired, fmt.Errorf("attach needs a terminal; use 'sortie logs %s' or 'sortie ssh %s COMMAND'", s.ID, s.ID))
	}
	cmd := `case $TERM in dumb|"") TERM=xterm-256color ;; esac; ` +
		`infocmp "$TERM" >/dev/null 2>&1 || TERM=xterm-256color; export TERM; ` +
		// -u: the SSH session has no locale (tailcat's server sets none), and tmux without UTF-8 draws
		// every non-ASCII character as _.
		"exec tmux -u attach -t " + tmuxTarget(s)
	// The dial retries for minutes before reporting an unreachable machine; say so instead of a blank screen.
	fmt.Fprintf(a.Err, "==> connecting to %s (Ctrl-C to stop)\n", s.ID)
	defer a.resumeWhile(ctx, s)()
	return vm.Attach(ctx, connOf(s), cmd, a.reconnecting)
}

// reconnecting reports a dropped attach/ssh connection before Attach
// retries. It runs while resumeWhile's loop goroutine writes Err, so it
// goes through writeErrLocked like resumeAgent (raw a.Err would race a
// non-goroutine-safe sink and interleave the two notices).
func (a *App) reconnecting(err error) {
	a.writeErrLocked(fmt.Sprintf("\r\n==> %s; reconnecting\r\n", textbound.SingleLine(textbound.RedactHome(err.Error()))))
}

// streamCmd runs cmd until it ends or ctx is cancelled (Ctrl-C). On cancellation Close terminates
// the session, then the goroutine is joined: it must not write to a.Out/a.Err after returning.
func (a *App) streamCmd(ctx context.Context, s *session.Session, cmd string) error {
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	// A failed local write (broken stdout pipe, full disk) must fail the
	// command instead of reading as a silent truncation of the stream. Wrap
	// both sinks: OnceWriter keeps only the first error, so Run's own error
	// joins it below when the ssh copy reports success anyway.
	outW := textbound.NewOnceWriter(a.Out)
	// errWriter (writeMu) not raw a.Err: ssh copies stderr on its own
	// goroutine while resumeWhile (attach/ssh) may write a.Err from its
	// loop goroutine — same sink, two locks would still race bytes.Buffer.
	errW := textbound.NewOnceWriter(a.errWriter())
	// Run the command on the caller's ctx: cancelling it closes the SSH
	// connection (RunCtx's AfterFunc), so the stream ends promptly instead
	// of pinning a goroutine on a Background run that only v.Close() below
	// could end. The close+join on the cancel branch joins it either way.
	go func() { done <- v.RunCtx(ctx, cmd, os.Stdin, outW, errW) }()
	select {
	case err = <-done:
	case <-ctx.Done():
		err = ctx.Err()
		v.Close()
		<-done // Run errors once the connection closes; join before touching callers' writers again
	}
	v.Close()
	if werr := outW.Err(); werr != nil {
		err = errors.Join(err, fmt.Errorf("write streamed output: %w", werr))
	}
	if werr := errW.Err(); werr != nil {
		err = errors.Join(err, fmt.Errorf("write streamed output: %w", werr))
	}
	return err
}

func (a *App) logs(ctx context.Context, s *session.Session) error {
	if !s.Runs() {
		return errors.New("this session runs no profile, so it has no log")
	}
	// No Canceled-swallow: README/help promise exit 130 on Ctrl-C/SIGTERM,
	// and Main maps a returned context.Canceled to 130. Swallowing it here
	// made `logs` exit 0 on interrupt, unlike every other command.
	return a.streamCmd(ctx, s, "tail -n +1 -F "+remote.Path(sessionDirPath(s)+"/run.log")+" 2>/dev/null")
}

// ssh opens a shell in the checkout, or runs COMMAND there. The first argument is a session ID when one
// with that name exists.
func (a *App) ssh(ctx context.Context, args []string) error {
	// A leading "--" means the next word is the remote COMMAND even when it
	// looks like a flag (only the first word may be a session ID, and "--"
	// is not one); dispatch passes it through unstripped for this check.
	forced := hasDoubleDash(args)
	if forced {
		args = args[1:]
	}
	id := ""
	if !forced && len(args) > 0 && a.Store.Exists(args[0]) {
		id, args = args[0], args[1:]
	}
	if !forced && id == "" && len(args) > 0 && isFlagArg(args[0]) {
		return usageErrf("ssh: unknown flag (see sortie ssh --help)")
	}
	s, err := a.resolve(ctx, id)
	if err != nil {
		return err
	}
	var cd string
	if s.Gauntlet() {
		cd = "cd " + remote.Path(s.Workdir) + " 2>/dev/null; "
	}
	if len(args) == 0 {
		return a.sshShell(ctx, s, cd)
	}
	cmd := cd + strings.Join(args, " ") // joined like ssh joins its command words
	if term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
		v, err := vm.Dial(ctx, connOf(s))
		if err != nil {
			return err
		}
		defer v.Close()
		defer a.resumeWhile(ctx, s)()
		// Interactive preserves the remote exit status as *ssh.ExitError; map
		// it to a silent exitCode so Main exits with the remote command's code
		// (its output already went to the terminal), identically to the
		// piped path below.
		err = v.Interactive(ctx, cmd)
		return exitCodeForRemote(err)
	}
	err = a.streamCmd(ctx, s, cmd)
	return exitCodeForRemote(err)
}

func (a *App) sshShell(ctx context.Context, s *session.Session, cd string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return withKind(kindTTYRequired, fmt.Errorf("ssh with no command needs a terminal; give a COMMAND (sortie ssh %s COMMAND)", s.ID))
	}
	defer a.resumeWhile(ctx, s)()
	return vm.Attach(ctx, connOf(s), cd+`exec "${SHELL:-bash}" -l`, a.reconnecting)
}

// exitCodeForRemote maps a remote command's *ssh.ExitError to this process's
// exit status (silent: output already shown), or returns err unchanged when
// it carries no in-range status.
func exitCodeForRemote(err error) error {
	if exitErr, ok := errors.AsType[*ssh.ExitError](err); ok {
		if code := exitErr.ExitStatus(); code >= 0 && code <= 255 {
			return exitCode(code)
		}
	}
	return err
}

// runState asks the machine whether gauntlet still runs: "running", "exited N", or "gone" when neither
// the tmux session nor an exit status exists.
func runState(ctx context.Context, s *session.Session) (string, error) {
	if !s.Runs() {
		return "disabled", nil
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	v, err := vm.Probe(ctx, connOf(s))
	if err != nil {
		return "", err
	}
	defer v.Close()
	ec := remote.Path(sessionDirPath(s) + "/exit-code")
	return v.OutputCtx(ctx, fmt.Sprintf(`if [ -f %[1]s ]; then echo "exited $(cat %[1]s)"; `+
		`elif tmux has-session -t %[2]s 2>/dev/null; then echo running; else echo gone; fi`,
		ec, tmuxTarget(s)))
}

func (a *App) status(ctx context.Context, s *session.Session) error {
	b, err := backendFor(s)
	if err != nil {
		return err
	}
	// Machine status and run state are independent probes; for the ssh
	// backend both dial the same server, so run them concurrently instead
	// of paying two sequential dial+handshake round trips.
	var wg sync.WaitGroup
	var machine backend.Status
	var machineErr error
	var run string
	var runErr error
	wg.Go(func() {
		pctx, cancel := context.WithTimeout(ctx, probeTimeout)
		defer cancel()
		machine, machineErr = backend.StatusErrOf(pctx, b, s)
	})
	wg.Go(func() {
		run, runErr = runState(ctx, s)
		if runErr != nil {
			run = "unknown (" + runErr.Error() + ")"
		}
	})
	wg.Wait()
	// A bare "unknown" hid why the machine could not be read (expired
	// grok login, refused SSH); the run line already names its cause, so
	// the machine line gets the same instead of a second silent unknown.
	var cause string
	if machine == backend.Unknown && machineErr != nil && ctx.Err() == nil {
		cause = textbound.SingleLine(textbound.RedactHome(machineErr.Error()))
	}
	resumed := (run == "running" || runErr != nil || !s.Runs()) && machine == backend.Finished && a.resumeAgent(ctx, s, false)
	if a.json {
		return a.emit(struct {
			ID           string  `json:"id"`
			Backend      string  `json:"backend"`
			Repo         *string `json:"repo"`
			Branch       *string `json:"branch"`
			Profile      string  `json:"profile"`
			Machine      string  `json:"machine"`
			MachineError *string `json:"machine_error"`
			Run          string  `json:"run"`
			Resumed      bool    `json:"resumed"`
		}{s.ID, s.Backend, optional(s.Repo), optional(s.Branch), s.ProfileName(), string(machine), optional(cause),
			textbound.SingleLine(textbound.RedactHome(run)), resumed})
	}
	shown := string(machine)
	if cause != "" {
		shown += " (" + cause + ")"
	}
	if resumed {
		shown += " (agent resumed)"
	}
	// run is remote stdout (exit-code file contents): sanitize at this
	// sole free-form display sink, like pull/doctor do for remote text.
	fmt.Fprintf(a.Out, "session  %s\nbackend  %s\nrepo     %s@%s\nmachine  %s\nrun      %s\n",
		s.ID, s.Backend, s.Repo, s.Branch, shown, textbound.SingleLine(textbound.RedactHome(run)))
	return nil
}

// wait polls until the profile exits and returns its exit status as this process's.
func (a *App) wait(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	a.setUsage(fs, "sortie wait [--interval DUR] [ID]", "Block until the profile exits; exit with its status.")
	every := fs.Duration("interval", waitInterval, "poll period")
	help, err := a.parseFlagsErr(fs, args)
	if help {
		return nil
	}
	if err != nil {
		return err
	}
	if *every <= 0 {
		return usageErrf("--interval must be positive")
	}
	if fs.NArg() > 1 {
		return usageErrf("wait: expected at most one session ID")
	}
	if id := fs.Arg(0); id != "" && !session.ValidID(id) {
		return usageErrf("invalid session id")
	}
	s, err := a.resolve(ctx, fs.Arg(0))
	if err != nil {
		return err
	}
	if !s.Runs() {
		return errors.New("this session runs no profile to wait for")
	}
	misses := 0
	triedResume := false
	for {
		st, err := runState(ctx, s)
		switch {
		case err != nil:
			if !triedResume {
				triedResume = true
				a.resumeAgent(ctx, s, false)
			}
			if misses++; misses >= waitMisses {
				return fmt.Errorf("machine unreachable %d times in a row: %w", misses, err)
			}
		case st == "gone":
			return errors.New("no run on the machine: neither a tmux session nor an exit status")
		case strings.HasPrefix(st, "exited "):
			code, err := strconv.Atoi(strings.TrimPrefix(st, "exited "))
			if err != nil {
				return fmt.Errorf("bad exit status from the machine")
			}
			fmt.Fprintf(a.Err, "==> profile in session %s exited with %d\n", s.ID, code)
			if code < 0 || code > 255 {
				// A shell exit status cannot leave 0..255; anything else in
				// the file is corrupt, and returning it would truncate in
				// os.Exit on some platforms or read as success (256 -> 0).
				return fmt.Errorf("profile exit status out of range: %d", code)
			}
			if a.json {
				if err := a.emit(struct {
					ID       string `json:"id"`
					ExitCode int    `json:"exit_code"`
				}{s.ID, code}); err != nil {
					return err
				}
			}
			return exitCode(code)
		case st == "running":
			misses = 0
			triedResume = false
			a.resumeAgent(ctx, s, false)
		default:
			// Fail closed like every sibling string protocol: remote
			// stdout is "running", "exited N", or "gone" by construction
			// (runState). Anything else is a remote shell/config anomaly
			// (MOTD/banner bleeding into stdout, a wrapped exit-code
			// file, a future run.sh change); treating it as running
			// would reset the miss counter and wait forever on a run
			// that already ended. Surface it instead.
			return fmt.Errorf("bad run state from the machine")
		}
		if err := a.sleep(ctx, *every); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
}

// pull copies the commits made on the machine since the run started (plus any
// uncommitted work, snapshotted as refs/sortie/wip) into the local repo as
// refs/remotes/sortie-ID/*, through a git bundle streamed over SSH: no GitHub
// push needed.
func (a *App) pull(ctx context.Context, s *session.Session) error {
	if !s.Gauntlet() {
		return errors.New("this session has no managed checkout to pull")
	}
	gitDir, err := gitrepo.GitCtx(ctx, "-C", s.Dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return fmt.Errorf("local repo %s: %w", textbound.DisplayPath(s.Dir), err)
	}
	// Sweep bundles stranded by a killed pull (its deferred Remove never
	// ran): each is up to maxBundleBytes in .git, and nothing else ever
	// revisits them. The age must exceed pullTimeout, which bounds how
	// long a live bundle temp streams; 2*pullTimeout keeps a just-timed-out
	// peer's temp one more round.
	textbound.PruneStaleTempsAt(gitDir, "sortie-*.bundle", 2*pullTimeout, a.now())
	f, err := os.CreateTemp(gitDir, "sortie-"+s.ID+"-*.bundle")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		f.Close()
		return err
	}
	var errb bytes.Buffer
	errW := textbound.NewBoundedWriter(&errb, textbound.ErrorSnippetBytes)
	// Fixed committer date: commit-tree otherwise stamps now, so an
	// unchanged rerun mints a new wip commit every second and the ref
	// moves under the user. The epoch ident makes the same tree+parent
	// produce the same commit, so rerunning pull converges on one wip.
	cmd := worktreeCmd(s) + ` && if [ "$t" != "$(git rev-parse 'HEAD^{tree}')" ]; then ` +
		`git update-ref refs/sortie/wip "$(GIT_COMMITTER_DATE='1970-01-01T00:00:00Z' GIT_AUTHOR_DATE='1970-01-01T00:00:00Z' git -c user.name=sortie -c user.email=sortie@invalid commit-tree "$t" -p HEAD -m 'uncommitted work on the machine')"; ` +
		`else git update-ref -d refs/sortie/wip 2>/dev/null; true; fi && git bundle create - --branches --glob='refs/sortie/*' ^` + remote.Quote(s.Base)
	// Bundle streams to disk (temp file removed below); cap its size with both
	// the shared bounded writer and cappedFile so a runaway machine cannot
	// fill the local disk. ErrOverflow fails pull.
	bundleW := textbound.NewBoundedWriter(&cappedFile{f: f, limit: maxBundleBytes}, maxBundleBytes)
	pullCtx, pullCancel := context.WithTimeout(ctx, pullTimeout)
	err = v.RunCtx(pullCtx, cmd, nil, bundleW, errW)
	pullCancel()
	if err == nil {
		err = bundleW.Err()
	}
	v.Close()
	// Flush the bundle before fetching it: pull is the only copy of
	// machine-only work leaving the remote, and rm/drain may wipe the
	// machine right after a successful pull. Without the sync a power
	// loss can roll the fetched refs back while rm already destroyed
	// the source — ack'd-but-not-durable on the data that matters.
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	// "no new commits" is only safe when the failed bundle is the empty
	// one git refuses: a partial bundle (disk full mid-stream, capped
	// writer, kill) can carry the same fatal line yet hold a truncated
	// pack whose fetch would be silently short. git writes the bundle
	// header ("# v2 git bundle\n") before refusing, then nothing — so
	// size, not stderr text alone, decides: header-only is empty.
	if err != nil && strings.Contains(errb.String(), "empty bundle") {
		if head, herr := textbound.ReadCappedFile(path, len("# v2 git bundle\n\n")); herr == nil && len(head) <= len("# v2 git bundle\n\n") && strings.HasPrefix(string(head), "# v2 git bundle\n") {
			fmt.Fprintln(a.Err, "==> no new commits on the machine")
			if a.json {
				return a.emit(pullResult{s.ID, []pullRef{}})
			}
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("git bundle on the machine: %w: %s", err, textbound.RedactHome(textbound.SingleLine(errb.String())))
	}
	ns := "refs/remotes/sortie-" + s.ID
	if _, err := gitrepo.GitCtx(ctx, "-C", s.Dir, "fetch", "-q", path, "+refs/heads/*:"+ns+"/*", "+refs/sortie/*:"+ns+"/*"); err != nil {
		return err
	}
	// Make the fetched objects and refs durable before acking pull: git
	// fetch fsyncs nothing (--no-auto-maintenance aside, it never syncs),
	// and rm/drain may wipe the machine (the source) right after pull
	// returns. Without this a power loss rolls the pack/ref back to absent
	// while the machine copy is already gone — ack'd-but-not-durable on the
	// only copy of machine-only work. Sync the fetched pack/objects and the
	// ref files, then their dirs, so the whole set survives or none is acked.
	if err := syncFetchedRefs(gitDir, ns); err != nil {
		return fmt.Errorf("pull is not durable on the local repo %s: %w (rerun pull before rm)", textbound.DisplayPath(s.Dir), err)
	}
	refs, err := gitrepo.GitCtx(ctx, "-C", s.Dir, "for-each-ref", "--format=%(refname:short) %(subject)", ns)
	if err != nil {
		return err
	}
	if a.json {
		res := pullResult{s.ID, []pullRef{}}
		for line := range strings.SplitSeq(refs, "\n") {
			if ref, subject, _ := strings.Cut(line, " "); ref != "" {
				res.Refs = append(res.Refs, pullRef{ref, textbound.SingleLine(subject)})
			}
		}
		return a.emit(res)
	}
	// Commit subjects are remote-controlled text reaching the operator
	// terminal: strip controls/bidi like every other snippet.
	fmt.Fprintln(a.Out, textbound.Snippet(refs))
	return nil
}

// syncFetchedRefs fsyncs the files a pull fetch just created — pack files,
// loose objects, and the refs/remotes/sortie-ID/* ref files (plus packed-refs
// when git packed them) — then every directory holding them, deepest first.
// A directory sync alone does not flush file data, and a file sync alone
// does not flush a new directory entry; pull needs both before it may ack
// work whose only other copy rm is about to wipe (see pull). Only the fetched
// namespace and the pack/object stores are walked: pre-existing unrelated
// objects are already durable from whenever they were acked. A missing path
// (e.g. a fetch that reused an existing pack) is skipped, not an error —
// the next fetch's walk covers whatever this one lacked. Ceiling: git may
// also write a cruft pack or update FETCH_HEAD; those carry no ref pull
// acks, and the pack walk covers objects/pack whole.
func syncFetchedRefs(gitDir, ns string) error {
	var files []string
	dirs := map[string]bool{
		filepath.Join(gitDir, "objects", "pack"): true, filepath.Join(gitDir, "objects"): true,
		filepath.Join(gitDir, "refs"): true, gitDir: true,
	}
	packDir := filepath.Join(gitDir, "objects", "pack")
	if ents, err := os.ReadDir(packDir); err == nil {
		for _, e := range ents {
			// tmp_* is a fetch still staging its pack (renamed to
			// pack-*.pack on completion): never ack a temp; the
			// re-walk below covers the renamed result.
			if !e.IsDir() && !strings.HasPrefix(e.Name(), "tmp_") {
				files = append(files, filepath.Join(packDir, e.Name()))
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return textbound.RedactFSErr(err)
	}
	// Loose objects: a bundle fetch normally writes a pack, but a small
	// fetch can land loose (transfer.fsckObjects / fetch.negotiationAlgorithm
	// variants, a future git). The comment above claims them synced;
	// walk objects/??/* so a loose object this fetch wrote is fsynced too.
	// Pre-existing loose objects are re-synced harmlessly (idempotent).
	objDir := filepath.Join(gitDir, "objects")
	if ents, err := os.ReadDir(objDir); err == nil {
		for _, e := range ents {
			if !e.IsDir() || len(e.Name()) != 2 {
				continue
			}
			sub := filepath.Join(objDir, e.Name())
			if fents, ferr := os.ReadDir(sub); ferr == nil {
				for _, fe := range fents {
					if !fe.IsDir() && !strings.HasPrefix(fe.Name(), "tmp_") {
						files = append(files, filepath.Join(sub, fe.Name()))
					}
				}
			} else if !errors.Is(ferr, os.ErrNotExist) {
				return textbound.RedactFSErr(ferr)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return textbound.RedactFSErr(err)
	}
	refDir := filepath.Join(gitDir, filepath.FromSlash(ns))
	// Ancestor ref dirs: the first pull for a session creates
	// refs/remotes/ and refs/remotes/sortie-ID/ ; syncing only the leaf
	// leaves their entries in refs/remotes unsynced, so a power loss can
	// roll the whole namespace back while rm wipes the machine copy.
	// Walk every parent from gitDir down to refDir.
	for d := refDir; ; {
		dirs[d] = true
		parent := filepath.Dir(d)
		if parent == filepath.Clean(gitDir) || parent == d {
			break
		}
		d = parent
	}
	if _, err := os.Stat(refDir); err == nil {
		if err := filepath.WalkDir(refDir, func(p string, de os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !de.IsDir() {
				files = append(files, p)
			}
			return nil
		}); err != nil {
			return textbound.RedactFSErr(err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return textbound.RedactFSErr(err)
	}
	for _, name := range []string{"packed-refs"} {
		p := filepath.Join(gitDir, name)
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return textbound.RedactFSErr(err)
		}
	}
	synced := make(map[string]bool, len(files))
	for _, f := range files {
		if err := syncFile(f); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				// A sibling pull's fetch is still staging its pack
				// (tmp_rev_* → pack-*.pack rename): the vanished entry
				// was never this fetch's to ack, and the sibling's own
				// sync pass covers its renamed result. Retry the walk
				// a few times so a pack this fetch just wrote is not
				// skipped merely for racing a sibling's temp cleanup.
				continue
			}
			return fmt.Errorf("sync pulled file %s: %w", textbound.DisplayPath(f), err)
		}
		synced[f] = true
		dirs[filepath.Dir(f)] = true
	}
	// Re-walk once: a pack either pull renamed into place after our first
	// listing must be synced before either pull acks (same session, same
	// refs — the surviving pack carries both fetches' objects). A vanished
	// temp is not a failure; a still-present synced pack is the proof.
	// Packs the first pass already synced are skipped: fsyncing the
	// largest files in the repo twice per pull is the second sync's whole
	// cost with no durability gain (a renamed-in pack is a new path, so
	// it is never in synced).
	if ents, err := os.ReadDir(packDir); err == nil {
		for _, e := range ents {
			if e.IsDir() || strings.HasPrefix(e.Name(), "tmp_") {
				continue
			}
			p := filepath.Join(packDir, e.Name())
			if synced[p] {
				continue
			}
			if err := syncFile(p); err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return fmt.Errorf("sync pulled file %s: %w", textbound.DisplayPath(p), err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return textbound.RedactFSErr(err)
	}
	// Deepest first: a child dir's entry must be durable in its parent
	// before the parent's own sync is relied on — the ancestor order
	// session/store and logs use.
	var ds []string
	for d := range dirs {
		ds = append(ds, d)
	}
	for i := 0; i < len(ds); i++ {
		for j := i + 1; j < len(ds); j++ {
			if len(ds[j]) > len(ds[i]) {
				ds[i], ds[j] = ds[j], ds[i]
			}
		}
	}
	for _, d := range ds {
		if _, err := os.Stat(d); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return textbound.RedactFSErr(err)
		}
		if err := textbound.SyncDir(d); err != nil {
			return fmt.Errorf("sync dir %s: %w", textbound.DisplayPath(d), textbound.RedactFSErr(err))
		}
	}
	return nil
}

// syncFile fsyncs one pulled file's bytes (SyncDir fsyncs only entries).
// ErrNotExist is preserved (not redacted away) so a vanished sibling temp
// reads as a skip to the caller; other errors are redacted for sharing.
func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return err
		}
		return textbound.RedactFSErr(err)
	}
	serr := f.Sync()
	cerr := f.Close()
	if serr != nil {
		return textbound.RedactFSErr(serr)
	}
	return textbound.RedactFSErr(cerr)
}

func (a *App) list(ctx context.Context) error {
	all, err := a.Store.List()
	if err != nil {
		// Corrupt files are skipped by List (named here); the good
		// sessions still list so recovery of the rest is not blocked.
		fmt.Fprintf(a.Err, "warning: %s\n", textbound.SingleLine(textbound.RedactHome(err.Error())))
	}
	if len(all) == 0 {
		if a.json {
			return a.emit(struct {
				Items []lsItem `json:"items"`
			}{[]lsItem{}})
		}
		fmt.Fprintln(a.Out, "no sessions")
		return nil
	}
	states := make([]backend.Status, len(all))
	// Per-session probe causes: a bare "unknown" column hid why (expired
	// login, unreachable host, unrebuildable backend) every row read
	// unknown. Collected and warned once per failed row after the pool
	// joins, so ls stderr names the cause without interleaving workers.
	probeErrs := make([]error, len(all))
	for i := range states {
		states[i] = backend.Unknown
	}
	// Fixed worker pool: one probe goroutine per session would grow stacks
	// without bound as the store accumulates sessions (each waiting probe
	// is a goroutine + its backend state). Workers pull indices instead.
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := min(listProbes, len(all))
	for range workers {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					continue
				}
				b, err := backendFor(all[i])
				if err != nil {
					probeErrs[i] = err
					continue
				}
				// An ssh session's Status is itself an SSH dial, and a
				// Running refreshVersions then dialed again (with the
				// full retry policy) for one --version pair: two
				// handshakes + two known_hosts parses per running row.
				// Probe once here and refresh over that same connection;
				// a successful dial is exactly the ssh backend's Running
				// (ssh.go StatusErr), and a failed one names the same
				// cause. Cloud/agy statuses never dial, so they keep
				// the StatusErrOf + separate refresh shape.
				if all[i].Transport == session.TransportSSH {
					// versionProbeTimeout (20s), not probeTimeout: the ssh
					// backend's own Status bound this dial at 20s, and the
					// shared probe must not silently widen it to a minute.
					pctx, pcancel := context.WithTimeout(ctx, versionProbeTimeout)
					v, perr := vm.Probe(pctx, connOf(all[i]))
					pcancel()
					if perr != nil {
						probeErrs[i] = fmt.Errorf("probe %s: %w", all[i].Addr, perr)
						continue
					}
					states[i] = backend.Running
					if all[i].Gauntlet() {
						a.refreshVersionsOn(ctx, v, all[i])
					}
					v.Close()
					continue
				}
				pctx, cancel := context.WithTimeout(ctx, probeTimeout)
				states[i], probeErrs[i] = backend.StatusErrOf(pctx, b, all[i])
				cancel()
				if states[i] == backend.Running {
					a.refreshVersions(ctx, all[i])
				}
			}
		})
	}
feed:
	for i := range all {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	// One warning per failed probe, after the pool joins (workers would
	// interleave lines). A cancelled ctx explains Unknown rows itself.
	if ctx.Err() == nil {
		for i, perr := range probeErrs {
			if perr != nil {
				fmt.Fprintf(a.Err, "warning: %s: machine status unknown: %s\n", all[i].ID,
					textbound.SingleLine(textbound.RedactHome(perr.Error())))
			}
		}
	}
	if a.json {
		items := make([]lsItem, len(all))
		for i, s := range all {
			items[i] = lsItem{ID: s.ID, Backend: s.Backend, Machine: string(states[i]), Repo: optional(s.Repo),
				Branch: optional(s.Branch), Profile: s.ProfileName(), Created: s.Created.UTC().Format(time.RFC3339),
				DeployKey: s.DeployKeyID != 0, SortieVersion: optional(s.SortieVersion),
				GauntletVersion: optional(s.GauntletVersion), MicroagentVersion: optional(s.MicroagentVersion)}
		}
		return a.emit(struct {
			Items []lsItem `json:"items"`
		}{items})
	}
	w := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tBACKEND\tMACHINE\tREPO\tAGE\tKEY\tSORTIE\tGAUNTLET\tMICROAGENT")
	// One clock read for the whole listing: ages in one table are
	// comparable, and a long probe above does not skew later rows
	// (sessionAge re-read a.now() per row; behaviour identical at
	// minute rounding except across a minute boundary mid-print).
	now := a.now()
	for i, s := range all {
		key := "-"
		if s.DeployKeyID != 0 {
			key = "yes"
		}
		// No ARGS column: s.Args are free-form gauntlet flags/values and may carry
		// paths, prompts or other personal data; ls needs only enough to tell
		// sessions apart, which ID/REPO/AGE already give. The full args stay in
		// the 0600/0700 session file the operator owns.
		fmt.Fprintf(w, "%s\t%s\t%s\t%s@%s\t%s\t%s\t%s\t%s\t%s\n", s.ID, s.Backend, states[i], s.Repo, s.Branch,
			sessionAgeAt(now, s.Created), key, orNA(s.SortieVersion), orNA(s.GauntletVersion), orNA(s.MicroagentVersion))
	}
	return w.Flush()
}

// refreshVersions reads the gauntlet and microagent versions installed in a running session's
// directory and saves them when they differ from the recorded ones: an update on the machine
// (bin/gauntlet update, then a hot reload) changes them after launch. A machine that does not
// answer, or answers with anything but two version lines, keeps what was recorded.
func (a *App) refreshVersions(ctx context.Context, s *session.Session) {
	if !s.Gauntlet() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, versionProbeTimeout)
	defer cancel()
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return
	}
	defer v.Close()
	a.refreshVersionsOn(ctx, v, s)
}

// refreshVersionsOn is refreshVersions over an already-dialed connection:
// list's ssh path probes with that connection, so the version read pays
// no second dial. The caller owns v (and its time bound).
func (a *App) refreshVersionsOn(ctx context.Context, v *vm.VM, s *session.Session) {
	ctx, cancel := context.WithTimeout(ctx, versionProbeTimeout)
	defer cancel()
	d := qSessionDir(s)
	out, err := v.OutputCtx(ctx, d+"/bin/gauntlet --version && "+d+"/bin/microagent --version")
	if err != nil {
		return
	}
	g, gok := releaseTag(out, 0, "gauntlet")
	m, mok := releaseTag(out, 1, "microagent")
	if !gok || !mok || (g == s.GauntletVersion && m == s.MicroagentVersion) {
		return
	}
	c := *s
	c.GauntletVersion, c.MicroagentVersion = g, m
	if err := a.Store.Save(&c); err != nil {
		a.writeErrLocked(fmt.Sprintf("warning: %s: cannot record installed versions: %s\n", s.ID,
			textbound.SingleLine(textbound.RedactHome(err.Error()))))
		return
	}
	// ls workers call this concurrently for distinct all[i] elements.
	// Mutating *s here raced the main goroutine's table formatting
	// after wg.Wait only if a worker outlived Wait — it does not, and
	// the assignment happens-before Wait via wg, so the row below sees
	// refreshed versions. But refreshVersions also runs on the single-
	// threaded status path? No: only ls calls it. Keep the write-back
	// (ls rows show refreshed versions this invocation) — it is safe
	// because each worker owns its index and Wait joins before reads.
	*s = c
}

// releaseTag turns line lineIndex of `--version` output ("gauntlet 1.55.0") into the release tag
// recorded at launch ("v1.55.0"). The only valid lineIndex values are 0 and 1
// (the two `--version` lines); any other index is rejected, not indexed.
// Store.Save validates the result as remote input.
func releaseTag(out string, lineIndex int, name string) (string, bool) {
	lines := strings.Split(out, "\n")
	if len(lines) != 2 || lineIndex < 0 || lineIndex >= len(lines) {
		return "", false
	}
	f := strings.Fields(lines[lineIndex])
	if len(f) != 2 || f[0] != name {
		return "", false
	}
	return "v" + strings.TrimPrefix(f[1], "v"), true
}

// sessionAgeAt is the wall-clock age of a persisted instant for display only. Created carries no
// monotonic reading (it was marshalled to JSON), so a backward clock step between runs would
// otherwise show a huge negative age; clamp at zero. Within one run, timeouts and retries use
// monotonic timers (context deadlines, time.After), never this value.
//
// A zero Created (legacy/minimal file with no instant) is unknown, not year 1:
// now.Sub(zero) saturates at the maximum Duration (~292 years), so report 0
// rather than a fabricated age. Genuinely old instants still saturate honestly.
func sessionAgeAt(now, created time.Time) time.Duration {
	if created.IsZero() {
		return 0
	}
	return max(now.Sub(created), 0).Round(time.Minute)
}

func (a *App) remove(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("rm", flag.ContinueOnError)
	a.setUsage(fs, "sortie rm [--force] [ID | --all]", "")
	all := fs.Bool("all", false, "remove every session")
	force := fs.Bool("force", false, "allow removal of a VM-only cloud session or a machine with unpushed work or no connection")
	help, err := a.parseFlagsErr(fs, args)
	if help {
		return nil
	}
	if err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return usageErrf("rm: expected at most one session ID")
	}
	// --all with an ID is the more specific error, and any ID is a conflict
	// there, valid or not: check it before ID validity.
	if *all && fs.NArg() > 0 {
		return usageErrf("rm takes an ID or --all, not both")
	}
	if id := fs.Arg(0); id != "" && !session.ValidID(id) {
		return usageErrf("invalid session id")
	}
	var targets []*session.Session
	switch {
	case *all:
		var err error
		// --all acts on every session, so a corrupt file (skipped by
		// List) must fail closed: forgetting "every" session while
		// silently leaving the corrupt one behind would misreport the
		// sweep and strand its machine/key with no handle. Fix or
		// delete that one file first (docs/recovery.md).
		if targets, err = a.Store.List(); err != nil {
			return err
		}
	default:
		s, err := a.resolve(ctx, fs.Arg(0))
		if err != nil {
			return err
		}
		targets = []*session.Session{s}
	}
	var gh *github.Client
	var ghErr error // one credential failure must not strand the other sessions in --all
	var errs []error
	removed := []string{}
	for _, s := range targets {
		if s.Gauntlet() && gh == nil && ghErr == nil {
			var token string
			token, ghErr = github.TokenCtx(ctx)
			if ghErr == nil {
				gh = github.New(token).WithNow(a.Now).WithSleep(a.Sleep)
			}
		}
		if s.DeployKeyID != 0 && gh == nil {
			errs = append(errs, fmt.Errorf("session %s: deploy key %d cannot be deleted without a GitHub token: %w (nothing was removed)", s.ID, s.DeployKeyID, ghErr))
			continue
		}
		if err := a.removeOne(ctx, s, gh, *force); err != nil {
			errs = append(errs, fmt.Errorf("session %s: %w", s.ID, err))
		} else {
			removed = append(removed, s.ID)
		}
	}
	if a.json {
		// What was removed, also when some sessions failed: Main adds the error envelope.
		if err := a.emit(struct {
			Removed []string `json:"removed"`
		}{removed}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// prune never contacts the guest or issues a release. Only a provider that
// can confirm terminal state is eligible.
func (a *App) prune(ctx context.Context) error {
	sessions, err := a.Store.List()
	if err != nil {
		return err
	}
	removed := []string{}
	var errs []error
	var gh *github.Client
	var ghErr error
	for _, s := range sessions {
		b, err := backendFor(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("session %s: %w", s.ID, err))
			continue
		}
		check, ok := b.(interface {
			Prunable(context.Context, *session.Session) (bool, error)
		})
		if !ok {
			continue
		}
		pctx, cancel := context.WithTimeout(ctx, probeTimeout)
		stopped, err := check.Prunable(pctx, s)
		cancel()
		if err == nil && stopped {
			if s.Gauntlet() && gh == nil && ghErr == nil {
				var token string
				token, ghErr = github.TokenCtx(ctx)
				if ghErr == nil {
					gh = github.New(token).WithNow(a.Now).WithSleep(a.Sleep)
				}
			}
			if s.DeployKeyID != 0 && gh == nil {
				err = fmt.Errorf("deploy key cleanup requires a GitHub token: %w", ghErr)
			} else {
				err = a.forgetSession(ctx, s, gh)
			}
			if err == nil {
				removed = append(removed, s.ID)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("session %s: %w", s.ID, err))
		}
	}
	if a.json {
		errs = append(errs, a.emit(struct {
			Removed []string `json:"removed"`
		}{removed}))
	} else if len(removed) == 0 && len(errs) == 0 {
		fmt.Fprintln(a.Out, "no stopped sessions to prune")
	}
	return errors.Join(errs...)
}

// ensureLogDir creates logDir (0700, plus any missing store ancestors)
// and tightens a pre-existing wider dir, then fsyncs each parent that a
// creation may have entered. The fsync is what makes the salvaged-log
// claim in docs/recovery.md hold: saveRunLog/writeDroppedWork fsync the
// file and the logs dir, but without the parent sync the logs dir's own
// entry can roll back on power loss -- the log and the dropped-work
// evidence vanish after rm already wiped the only remote copy. Syncing
// an existing parent is a no-op cost on every rm; failing closed beats
// wiping with evidence that is one crash from gone.
func ensureLogDir(logDir string) error {
	var created []string
	for d := filepath.Clean(logDir); ; {
		if _, err := os.Stat(d); err == nil {
			break
		}
		created = append(created, d)
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(logDir, 0o700); err != nil {
		return err
	}
	for _, d := range created {
		if err := textbound.SyncDir(filepath.Dir(d)); err != nil {
			return fmt.Errorf("sync log parent dir %s: %w", textbound.DisplayPath(filepath.Dir(d)), textbound.RedactFSErr(err))
		}
	}
	return nil
}

// removeOne saves the run log locally, refuses to drop unpushed work, wipes the session from the
// machine, releases it, deletes the deploy key and forgets the session. State goes last, so a failed
// step can be retried.
func (a *App) removeOne(ctx context.Context, s *session.Session, gh *github.Client, force bool) error {
	b, err := backendFor(s)
	if err != nil {
		return err
	}
	if !s.Runs() && b.Cloud() && s.Agent != "" && !force {
		return errors.New("releasing this VM deletes its files; copy out what you need, then use rm --force")
	}
	if s.Runs() && s.Addr == "" && s.Agent != "" {
		if !force {
			return errors.New("agent has no recorded address, so its files cannot be inspected (use --force to release it anyway)")
		}
		// A cloud session whose agent launched but whose address never
		// arrived: the VM may hold a checkout and log rm can never
		// inspect — the same unverified destruction as an unreachable
		// machine with an address. Record durable evidence before
		// Release archives the agent and the session file (the only
		// pointer to that work) is deleted, exactly as the unreachable
		// arm below does. No Agent means nothing was launched, so
		// there is nothing remote to lose.
		logDir := filepath.Join(a.Store.Dir, "logs")
		if werr := ensureLogDir(logDir); werr != nil {
			return fmt.Errorf("record unverified removal of session %s: %w (nothing was removed)", s.ID, werr)
		}
		if werr := writeDroppedWorkAt(logDir, s.ID, "unreachable: no address recorded (agent launched, address never arrived); checkout and log never inspected", a.now()); werr != nil {
			return fmt.Errorf("record unverified removal of session %s: %w (nothing was removed)", s.ID, werr)
		}
		fmt.Fprintf(a.Err, "==> %s: no address recorded, releasing without saving its log (--force); recorded in %s\n", s.ID, textbound.DisplayPath(filepath.Join(logDir, s.ID+".dropped")))
	}
	if s.Runs() && s.Addr != "" {
		pctx, cancel := context.WithTimeout(ctx, probeTimeout)
		v, err := vm.Probe(pctx, connOf(s))
		cancel()
		switch {
		case err != nil && !force:
			return fmt.Errorf("machine unreachable, so its files cannot be inspected (use --force to remove the session anyway): %w", err)
		case err != nil && force:
			// --force forgets an unreachable session (ssh or cloud) whose
			// checkout, log and unpushed work were never even inspected:
			// leave the same durable evidence as a checked drop, fsynced
			// before the session file (the only pointer to that work)
			// is deleted below. Cloud machines were exempt only because
			// Release archives the agent — that still destroys the
			// remote-only checkout unchecked, so it needs the record too.
			logDir := filepath.Join(a.Store.Dir, "logs")
			if werr := ensureLogDir(logDir); werr != nil {
				return fmt.Errorf("record unverified removal of session %s: %w (nothing was removed)", s.ID, werr)
			}
			if werr := writeDroppedWorkAt(logDir, s.ID, "unreachable: "+err.Error(), a.now()); werr != nil {
				return fmt.Errorf("record unverified removal of session %s: %w (nothing was removed)", s.ID, werr)
			}
			fmt.Fprintf(a.Err, "==> %s: machine unreachable, releasing without saving its log (--force); recorded in %s\n", s.ID, textbound.DisplayPath(filepath.Join(logDir, s.ID+".dropped")))
		default:
			err := a.drain(ctx, v, s, b.Cloud(), force)
			v.Close()
			if err != nil {
				return err
			}
		}
	}
	if err := b.Release(ctx, s); err != nil {
		return fmt.Errorf("release: %w", err)
	}
	return a.forgetSession(ctx, s, gh)
}

func (a *App) forgetSession(ctx context.Context, s *session.Session, gh *github.Client) error {
	if s.DeployKeyID != 0 {
		if err := gh.DeleteDeployKey(ctx, s.Repo, s.DeployKeyID); err != nil {
			return fmt.Errorf("deploy key: %w", err)
		}
	}
	// Sweep by the session title too: a kill between the create POST
	// succeeding and its ID being saved strands a write key this
	// session never recorded (DeleteDeployKey by ID cannot name it),
	// and a racing retry may have created a second under the same
	// title. The sweep is idempotent — a rerun finds none left.
	if s.Gauntlet() && gh != nil {
		if _, err := gh.DeleteDeployKeysByTitle(ctx, s.Repo, "sortie "+s.ID); err != nil {
			return fmt.Errorf("deploy key sweep: %w", err)
		}
	}
	if err := a.Store.Remove(s.ID); err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "==> removed %s\n", s.ID)
	return nil
}

// sessionGone reports whether the machine no longer has the session dir at
// all: a previous rm already wiped it (and saved the log) but died before
// forgetting the session, or the dir was deleted by hand. Absence is proof
// the wipe already happened — nothing, saved or unsaved, remains to lose.
// A probe error is not "gone": drain fails closed on it, so a transient
// failure cannot skip the log save and work check and wipe the dir unseen.
func sessionGone(ctx context.Context, v *vm.VM, s *session.Session) (bool, error) {
	out, err := v.OutputCtx(ctx, "test -d "+remote.Path(sessionDirPath(s))+" && echo present || echo gone")
	if err != nil {
		return false, fmt.Errorf("check the machine for the session directory: %w", err)
	}
	switch out {
	case "gone":
		return true, nil
	case "present":
		return false, nil
	default:
		return false, fmt.Errorf("check the machine for the session directory: bad reply %q", textbound.Snippet(out))
	}
}

// drain keeps the log, checks for work only the machine has, then wipes the session there. Without
// force a failed log save or worktree check aborts the removal before anything is wiped: the check
// must fail closed, or a transient SSH error would silently delete the only copy of the work.
//
// Reruns converge: when the session dir is already gone the wipe is done, so
// drain succeeds without touching the saved log (re-saving would truncate
// the only copy to empty) and without failing the work check on a checkout
// that no longer exists.
func (a *App) drain(ctx context.Context, v *vm.VM, s *session.Session, cloud, force bool) error {
	gone, err := sessionGone(ctx, v, s)
	if err != nil {
		return err
	}
	if gone {
		return nil
	}
	logDir := filepath.Join(a.Store.Dir, "logs")
	if err := ensureLogDir(logDir); err != nil {
		return err
	}
	if err := v.RunCtx(ctx, stopRunCmd(s), nil, nil, nil); err != nil {
		return fmt.Errorf("stop the remote run before saving its files: %w", err)
	}
	logPath := filepath.Join(logDir, s.ID+".log")
	if err := a.saveRunLog(ctx, v, logDir, logPath, s); err != nil {
		if !force {
			if errors.Is(err, errLogUnchanged) {
				// The previously saved log is intact and nothing was wiped; the
				// transfer failure is not a save failure to mask.
				return err
			}
			return fmt.Errorf("save run log to %s: %w (sortie rm --force forgets the log too)", textbound.DisplayPath(logPath), err)
		}
		if errors.Is(err, errLogUnchanged) {
			fmt.Fprintf(a.Err, "==> %s: %s (--force)\n", s.ID, textbound.SingleLine(textbound.RedactHome(err.Error())))
		} else {
			fmt.Fprintf(a.Err, "==> %s: cannot save run log (%s); removing anyway (--force)\n", s.ID, textbound.SingleLine(textbound.RedactHome(err.Error())))
		}
	}
	if !s.Gauntlet() { // a script profile has no checkout to check
		return v.RunCtx(ctx, removeSessionCmd(s, cloud), nil, nil, nil)
	}
	// -n maxDrainCheckLines+1 bounds the transfer itself: one extra line
	// proves the listing exceeded the cap, so the fail-closed check below
	// fires without streaming an unbounded history over SSH.
	out, checkErr := v.OutputCtx(ctx, worktreeCmd(s)+` && { [ "$t" = "$(git rev-parse 'HEAD^{tree}')" ] || echo "$t uncommitted changes"; `+
		fmt.Sprintf("git log -n %d --format='%%H %%s' --branches --not --remotes; }", maxDrainCheckLines+1))
	// Bound the listing before the local batch-check: over the cap is a
	// failed check (fail-closed, .dropped records "unchecked:"), not a
	// silently truncated evidence list.
	if checkErr == nil && strings.Count(out, "\n")+1 > maxDrainCheckLines && out != "" {
		checkErr = fmt.Errorf("machine work check lists more than %d lines", maxDrainCheckLines)
	}
	if checkErr != nil {
		if !force {
			return fmt.Errorf("check the machine for work that is neither on GitHub nor pulled: %w (nothing was removed; --force drops it)", checkErr)
		}
		// --force with no check result has nothing to list, but the wipe still
		// needs durable evidence that an unverified destruction happened.
		if err := writeDroppedWorkAt(logDir, s.ID, "unchecked: "+checkErr.Error(), a.now()); err != nil {
			return fmt.Errorf("record unchecked dropped work for session %s: %w (nothing was removed)", s.ID, err)
		}
		fmt.Fprintf(a.Err, "==> %s: cannot check for unsaved work (%s); removing anyway (--force); recorded in %s\n", s.ID, textbound.SingleLine(textbound.RedactHome(checkErr.Error())), textbound.DisplayPath(filepath.Join(logDir, s.ID+".dropped")))
	} else if unsaved := notLocalCtx(ctx, s.Dir, out); unsaved != "" {
		if !force {
			// Count only: subjects are free-form personal text and need
			// not ride a shareable stderr error; --force keeps them in
			// the 0600 .dropped evidence file instead.
			n := strings.Count(strings.TrimSpace(unsaved), "\n") + 1
			return fmt.Errorf("the machine has %d line(s) of work that is neither on GitHub nor pulled (sortie pull fetches the commits; --force drops it)", n)
		}
		// --force drops the work, but never silently: durable evidence of
		// exactly what was destroyed (SHAs + subjects, fsynced) stays in
		// the state dir after the session file is gone, so the loss is
		// auditable. A failed evidence write fails closed even under
		// --force: wiping with no record is the bug this prevents.
		if err := writeDroppedWorkAt(logDir, s.ID, unsaved, a.now()); err != nil {
			return fmt.Errorf("record dropped work for session %s: %w (nothing was removed)", s.ID, err)
		}
		fmt.Fprintf(a.Err, "==> %s: dropping work that is neither on GitHub nor pulled (--force); SHAs recorded in %s\n", s.ID, textbound.DisplayPath(filepath.Join(logDir, s.ID+".dropped")))
	}
	return v.RunCtx(ctx, removeSessionCmd(s, cloud), nil, nil, nil)
}

// errLogUnchanged marks a failed log transfer that left the previously saved
// log untouched: drain extracted saveRunLog only because truncating ID.log in
// place destroyed the only surviving copy before the transfer failed.
var errLogUnchanged = errors.New("log transfer failed; saved log unchanged")

// saveRunLog transfers the machine log to a temp fsynced beside logPath, then
// renames it over logPath and fsyncs the dir. A failed or empty transfer
// never truncates a saved log: the temp publishes only after a complete
// transfer. A missing machine log with no prior copy publishes nothing.
func (a *App) saveRunLog(ctx context.Context, v *vm.VM, logDir, logPath string, s *session.Session) error {
	// Sweep stranded per-ID temp files left by a killed rm: this and
	// writeDroppedWorkAt defer their Remove, which SIGKILL never runs, and a
	// salvaged log temp is up to maxLogBytes. Only this session's own ID
	// prefix is swept, so a concurrent rm of a different session keeps its
	// live temp; StaleTempMaxAge is far past any publisher's seconds-old
	// temp. A stranded temp for an ID nobody touches again stays until that
	// ID's next rm, which is exactly the rerun that would otherwise collide.
	textbound.PruneStaleTempsAt(logDir, s.ID+".*.tmp", textbound.StaleTempMaxAge, a.now())
	tmp, err := os.CreateTemp(logDir, s.ID+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("%w: chmod: %w", errLogUnchanged, errors.Join(err, cerr))
	}
	logW := textbound.NewBoundedWriter(tmp, maxLogBytes)
	log := remote.Path(sessionDirPath(s) + "/run.log")
	rerr := v.RunCtx(ctx, "if [ -e "+log+" ] || [ -L "+log+" ]; then cat "+log+"; fi", nil, logW, nil)
	if rerr == nil {
		rerr = logW.Err()
	}
	var serr error
	if rerr == nil {
		serr = tmp.Sync()
	}
	cerr := errors.Join(serr, tmp.Close())
	if rerr != nil || cerr != nil {
		return fmt.Errorf("%w: %w", errLogUnchanged, errors.Join(rerr, cerr))
	}
	st, err := os.Stat(tmpPath)
	if err != nil {
		return err
	}
	if st.Size() == 0 {
		if _, err := os.Stat(logPath); err == nil {
			return fmt.Errorf("%w: machine log is empty but %s already holds the run", errLogUnchanged, textbound.DisplayPath(logPath))
		}
		return nil
	}
	if err := os.Rename(tmpPath, logPath); err != nil {
		return fmt.Errorf("%w: rename: %w", errLogUnchanged, err)
	}
	if err := textbound.SyncDir(logDir); err != nil {
		return fmt.Errorf("sync log dir %s: %w", textbound.DisplayPath(logDir), textbound.RedactFSErr(err))
	}
	fmt.Fprintf(a.Err, "==> log saved to %s\n", textbound.DisplayPath(logPath))
	return nil
}

// writeDroppedWork fsyncs the list of machine-only commits a --force rm is
// about to destroy, so the evidence outlives the session file and a crash.
// Written to a unique temp and renamed over the target: two concurrent
// --force rm runs (or a rerun racing itself) truncating one path in place
// interleave at separate offsets and leave a torn evidence file; the rename
// publishes one whole record or the other.
func writeDroppedWorkAt(logDir, id, unsaved string, now time.Time) error {
	path := filepath.Join(logDir, id+".dropped")
	textbound.PruneStaleTempsAt(logDir, id+".*.tmp", textbound.StaleTempMaxAge, now)
	tmp, err := os.CreateTemp(logDir, id+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath) // no-op after the rename
	if err := tmp.Chmod(0o600); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("chmod temp dropped-work evidence for %s: %w", id, errors.Join(err, cerr))
	}
	if _, err := tmp.WriteString(unsaved + "\n"); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("write dropped-work evidence for %s: %w", id, errors.Join(err, cerr))
	}
	if err := tmp.Sync(); err != nil {
		cerr := tmp.Close()
		return fmt.Errorf("sync dropped-work evidence for %s: %w", id, errors.Join(err, cerr))
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	if err := textbound.SyncDir(logDir); err != nil {
		return fmt.Errorf("sync log dir %s: %w", textbound.DisplayPath(logDir), textbound.RedactFSErr(err))
	}
	return nil
}

// notLocalCtx drops the lines ("<sha> <what>") whose object the local repo already has: commits, and the
// tree of uncommitted work, both fetched by pull. Existence for every SHA is asked in one
// `git cat-file --batch-check` process (stdin in, "<sha> missing" out), not one process per line;
// on any lookup failure every line is kept, so `rm` still refuses to drop unsaved work rather than
// guessing it is safe.
func notLocalCtx(ctx context.Context, repoDir, lines string) string {
	var keep []string
	var shas []string
	for line := range strings.Lines(lines) {
		line = strings.TrimRight(line, "\n")
		if line == "" {
			continue
		}
		keep = append(keep, line)
		sha, _, _ := strings.Cut(line, " ")
		if len(sha) == 40 && textbound.IsHex(sha) {
			shas = append(shas, sha)
		}
	}
	have := localObjectsCtx(ctx, repoDir, shas)
	if len(have) == 0 {
		return strings.Join(keep, "\n")
	}
	kept := keep[:0]
	for _, line := range keep {
		sha, _, _ := strings.Cut(line, " ")
		if have[sha] {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// localObjectsCtx reports which of the SHAs exist in repoDir; a run failure or a short reply returns nil,
// which the caller reads as "unknown, keep all".
func localObjectsCtx(ctx context.Context, repoDir string, shas []string) map[string]bool {
	if len(shas) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	// Same hardened -c prefix as gitrepo.GitCtx: cat-file reads repo
	// config too, and a crafted .git/config must not execute on this path.
	c := execctx.Command(ctx, "git", append(gitrepo.SafeConfigArgs(), "-C", repoDir, "cat-file", "--batch-check=%(objectname)")...)
	c.Stdin = strings.NewReader(strings.Join(shas, "\n") + "\n")
	var out bytes.Buffer
	// Replies are one line per query: 41 bytes each bounds the output.
	// Overflow fails closed below (nil = keep every line), never OOMs.
	outW := textbound.NewBoundedWriter(&out, int64(len(shas))*64+4096)
	c.Stdout = outW
	if err := c.Run(); err != nil || outW.Err() != nil {
		return nil
	}
	// One reply line per query, in query order: "<sha>" when present, "<sha> missing" when not.
	// Any other trailing word is still a miss-safe "not present" (only a bare hex40 line counts).
	var replies []string
	for line := range strings.Lines(out.String()) {
		replies = append(replies, strings.TrimSuffix(strings.TrimRight(line, "\n"), "\r"))
	}
	if len(replies) != len(shas) {
		return nil // a short or long reply would guess existence for the rest; keep every line
	}
	have := make(map[string]bool, len(shas))
	for i, sha := range shas {
		if replies[i] == sha {
			have[sha] = true
		}
	}
	return have
}

// worktreeCmd enters the checkout and sets $t to the tree of everything in it, untracked files included
// and ignored ones not, through a scratch index so the machine's own index and files stay untouched.
func worktreeCmd(s *session.Session) string {
	idx, err := wipIndexPath(s)
	if err != nil {
		// rand failure is a broken invariant; fall back to the fixed name
		// rather than failing the pull/rm check outright. Concurrent
		// callers then share the scratch index again (the pre-fix race),
		// but a working pull beats none.
		idx = sessionDirPath(s) + "/wip-index"
	}
	q := remote.Path(idx)
	// trap removes the scratch index on every exit (success and failure):
	// the && chain alone skipped the trailing rm when cp/add/write-tree
	// failed, leaking one wip-index-* (and any .lock) per failed pull/rm
	// in the session dir. rm -f of the index also removes its .lock name:
	// git writes <idx>.lock while building; on failure that lock file
	// survives next to the index, so the trap removes both. The success
	// path still removes explicitly so $t is set before callers append.
	// The index path reaches the trap through $WIP_IDX, never spliced into
	// the trap string: q is single-quoted (and may be "$HOME"/'…'), so
	// embedding it inside trap '…' or trap "…" breaks the quoting — at best
	// a syntax error, at worst path content executing when the trap fires.
	return fmt.Sprintf(`WIP_IDX=%[2]s && cd %[1]s && trap 'rm -f "$WIP_IDX" "$WIP_IDX.lock"' EXIT && rm -f %[2]s %[2]s.lock && { cp "$(git rev-parse --git-dir)/index" %[2]s 2>/dev/null; true; } && `+
		`GIT_INDEX_FILE=%[2]s git add -A && t=$(GIT_INDEX_FILE=%[2]s git write-tree) && rm -f %[2]s %[2]s.lock`, remote.Path(s.Workdir), q)
}

// wipIndexPath returns a per-call unique scratch-index path in the session
// dir. The fixed wip-index name made concurrent pulls (and pull racing rm's
// work check) collide on wip-index.lock and interleave rm/cp/add, so one
// failed spuriously or read a half-built index. Per-call uniqueness makes
// each run whole; worktreeCmd's EXIT trap removes the index (and its .lock)
// on success and failure alike, so reruns cannot accumulate scratch files.
func wipIndexPath(s *session.Session) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return sessionDirPath(s) + "/wip-index-" + hex.EncodeToString(b[:]), nil
}

// orNA shows an unrecorded value as n/a rather than blank.
func orNA(v string) string {
	if v == "" {
		return "n/a"
	}
	return v
}

// resumer is a backend whose agent can end its turn early and be asked to hold its VM again (grok).
type resumer interface {
	Resume(context.Context, *session.Session) (bool, error)
}

// resumeWhile starts the background agent-hold loop attach runs in raw
// mode and returns the join func (defer it): every resumeEvery it asks a
// resumable backend's agent to keep holding its VM while the interactive
// session goes. No loop for other backends; the join is still safe.
func (a *App) resumeWhile(ctx context.Context, s *session.Session) func() {
	if !canResume(s) {
		return func() {}
	}
	actx, stop := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() {
		for a.sleep(actx, resumeEvery) == nil {
			a.resumeAgent(actx, s, true)
		}
	})
	return func() {
		stop()
		wg.Wait()
	}
}

// canResume reports whether s's backend has agents resumeAgent can re-open.
func canResume(s *session.Session) bool {
	b, err := backendFor(s)
	if err != nil {
		return false
	}
	_, ok := b.(resumer)
	return ok
}

// resumeAgent re-opens a cloud agent's turn when it ended early while the run still goes, so the
// provider does not recycle the VM under it. A failure is a warning: the caller's own work does not
// depend on it. raw marks a terminal in raw mode (attach), which needs "\r\n" line ends.
func (a *App) resumeAgent(ctx context.Context, s *session.Session, raw bool) bool {
	b, err := backendFor(s)
	if err != nil {
		return false
	}
	r, ok := b.(resumer)
	if !ok {
		return false
	}
	lead, nl := "", "\n"
	if raw {
		lead, nl = "\r\n", "\r\n"
	}
	pctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	resumed, err := r.Resume(pctx, s)
	switch {
	case err != nil && ctx.Err() == nil:
		a.writeErrLocked(fmt.Sprintf("%s==> warning: %s%s", lead, textbound.SingleLine(textbound.RedactHome(err.Error())), nl))
	case resumed:
		a.writeErrLocked(fmt.Sprintf("%s==> agent %s had ended its turn while the run goes on; asked it to hold the VM again%s", lead, s.Agent, nl))
	}
	return resumed
}
