// Package cli implements the rvm-gauntlet commands: dispatch, flag parsing,
// launch/rollback, and every subcommand. It is the top layer: it imports
// every lower package and no lower package imports it.
package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/maci0/rvm-gauntlet/internal/backend"
	"github.com/maci0/rvm-gauntlet/internal/gitrepo"
	"github.com/maci0/rvm-gauntlet/internal/remote"
	"github.com/maci0/rvm-gauntlet/internal/retry"
	"github.com/maci0/rvm-gauntlet/internal/session"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
	"github.com/maci0/rvm-gauntlet/internal/vm"
)

// defaultBackend is used when neither --rvm-backend nor RVM_BACKEND names one.
const defaultBackend = "grok"

// usageHeader is the first line of usage, repeated at the top of per-command help.
const usageHeader = "rvm-gauntlet: run gauntlet for this git repo on a remote machine, attached like a local run\n"

const usage = `rvm-gauntlet: run gauntlet for this git repo on a remote machine, attached like a local run

USAGE
  rvm-gauntlet [rvm flags] [gauntlet flags...]   start a machine, run gauntlet there, attach
  rvm-gauntlet attach [ID]                       reattach to the run (detach: Ctrl-b d)
  rvm-gauntlet logs [ID]                         follow the gauntlet log
  rvm-gauntlet ssh [ID] [COMMAND...]             shell, or one command, in the checkout
  rvm-gauntlet status [ID]                       machine state and whether gauntlet still runs
  rvm-gauntlet wait [--interval DUR] [ID]        block until gauntlet exits; exit with its status
  rvm-gauntlet pull [ID]                         fetch the run's commits and uncommitted work (rvm-ID/wip)
  rvm-gauntlet ls|list                           list sessions, machine state and installed versions
  rvm-gauntlet rm [--force] [ID | --all]         stop the run, release the machine, delete its deploy key
  rvm-gauntlet doctor [rvm flags]                check local prerequisites for a backend
  rvm-gauntlet update|upgrade [--check]          replace this binary with the latest checksum-verified release
  rvm-gauntlet version|--version|-version        print the version
  rvm-gauntlet help [COMMAND]                    show help for the whole CLI or one command

RVM FLAGS (all other flags, and everything after --, go to gauntlet unchanged)
  --rvm-backend=NAME   %s (default: $RVM_BACKEND, else %s)
  --rvm-host=[USER@]HOST[:PORT]
                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts
  --rvm-detach         start the run but do not attach
  --rvm-profile=NAME   what runs on the machine: %s (default gauntlet); shell
                       opens a shell, the rest run a script (args after -- go to it)
  --rvm-profile-file=PATH
                       run your own script (needs a #! line), like cloud-init user data
  --rvm-env-file=PATH  NAME=VALUE lines exported to a script profile; uploaded over SSH
                       (mode 600), so join tokens never reach the agent prompt or argv
  --rvm-image=REF      run the script profile in this container image (docker on the machine,
                       privileged, host network)
  --rvm-keep           keep a cloud VM alive after the profile exits
  --rvm-message=TEXT   extra instructions for a cloud agent, carried out after it installs the
                       repository's dependencies and before gauntlet starts (no secrets: the
                       provider CLI receives it as an argument)
  --rvm-help           show this help

ID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one.

ENVIRONMENT
  RVM_BACKEND          default backend (grok, agy or ssh, case-insensitive; default grok)
  RVM_SSH_KEY          SSH private key (default ~/.ssh/id_ed25519); for cloud backends it must be
                       unencrypted (its public half is derived from it), for ssh, ssh-agent keys
                       (SSH_AUTH_SOCK) are offered too
  SSH_AUTH_SOCK        ssh-agent socket for the ssh backend; ignored for cloud backends
                       (a relative value is an error: absolute path only)
  MICROAGENT_CONFIG    microagent config to copy to the machine (default ~/.microagent/config.toml)
  GH_TOKEN, GITHUB_TOKEN
                       GitHub token, else the gh CLI's
  XDG_STATE_HOME       sessions live in $XDG_STATE_HOME/rvm-gauntlet (default
                       ~/.local/state/rvm-gauntlet; a relative value is an error)
  XDG_CACHE_HOME       release downloads cache (default: os.UserCacheDir + /rvm-gauntlet,
                       i.e. ~/.cache/rvm-gauntlet on Linux, ~/Library/Caches/rvm-gauntlet on macOS;
                       on Windows, $LocalAppData/rvm-gauntlet when XDG_CACHE_HOME is blank;
                       a relative XDG_CACHE_HOME is an error, a relative LocalAppData is ignored)
  TERM                 terminal type sent to the machine (default xterm-256color when unset
                       or containing whitespace/controls)

EXIT STATUS
  0    success; wait and ssh also exit 0 when the remote command exits 0
  1    an error (see the message on stderr); doctor uses it for a failed check;
       update --check also exits 1 when a newer release is available
  2    a usage error: a bad flag or argument, before anything ran
  130  interrupted (Ctrl-C or SIGTERM)
  Any other code comes only from wait or ssh, mirroring the remote exit status.
`

// cmdUsage holds per-command help for commands without their own flag.FlagSet:
// one "Usage: ..." line plus a short note, printed by every help path
// (CMD --help, CMD -h, help CMD) instead of the whole global text. wait, rm
// and update keep their FlagSet usage (with global header) as the single
// source, so the flag defaults cannot drift; doctor has no FlagSet of its
// own, so its entry lists the --rvm-* flags it accepts.
var cmdUsage = map[string]string{
	"attach":  "Usage: rvm-gauntlet attach [ID]\n\nID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one. Needs a terminal; detach with Ctrl-b d.\n",
	"logs":    "Usage: rvm-gauntlet logs [ID]\n\nFollow the gauntlet log. ID defaults as for attach.\n",
	"status":  "Usage: rvm-gauntlet status [ID]\n\nMachine state and whether gauntlet still runs. ID defaults as for attach.\n",
	"pull":    "Usage: rvm-gauntlet pull [ID]\n\nFetch the run's commits and uncommitted work (rvm-ID/wip). ID defaults as for attach.\n",
	"ssh":     "Usage: rvm-gauntlet ssh [ID] [COMMAND...]\n\nShell, or one command, in the checkout. The first argument is a session ID when one with that name exists. A shell needs a terminal; COMMAND exits with the remote command's status.\n",
	"ls":      "Usage: rvm-gauntlet ls\n\nList sessions: machine state (running, finished, stopped, refused, failed, unknown), deploy key, and versions: the rvm-gauntlet that launched it, and the gauntlet and microagent installed on it, read from each running machine (the last ones read for a stopped one; n/a for sessions from before 0.6.0).\n",
	"list":    "Usage: rvm-gauntlet list\n\nList sessions: machine state (running, finished, stopped, refused, failed, unknown), deploy key, and versions: the rvm-gauntlet that launched it, and the gauntlet and microagent installed on it, read from each running machine (the last ones read for a stopped one; n/a for sessions from before 0.6.0).\n",
	"doctor":  "Usage: rvm-gauntlet doctor [rvm flags]\n\n  --rvm-backend=NAME   %s (default: $RVM_BACKEND, else %s)\n  --rvm-host=[USER@]HOST[:PORT]\n                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts\n  --rvm-help           show this help\n\nCheck local prerequisites for a backend without starting anything.\n",
	"version": "Usage: rvm-gauntlet version|--version|-version\n\nPrint the version.\n",
}

// cmdHelp prints per-command help: the global header plus cmdUsage[cmd].
// doctor's entry carries the two usage format verbs (backend names, default).
func (a *App) cmdHelp(cmd string) {
	text, ok := cmdUsage[cmd]
	if !ok {
		a.help()
		return
	}
	fmt.Fprint(a.Out, usageHeader)
	if cmd == "doctor" {
		fmt.Fprintf(a.Out, text, strings.Join(backend.Names(), ", "), defaultBackend)
		return
	}
	fmt.Fprint(a.Out, text)
}

// exitCode is an error that carries a process exit status and prints nothing.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// usageError is a bad flag or argument, before anything ran: exit 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// usageErrf builds a usageError.
func usageErrf(format string, args ...any) error { return usageError{fmt.Sprintf(format, args...)} }

// App holds what every command shares.
type App struct {
	Version string
	Out     io.Writer
	Err     io.Writer
	// writeMu serializes writes to Out/Err that can be concurrent: an SSH
	// RunCtx copies stdout/stderr from separate goroutines onto one sink
	// (setup/rollback pass a.Err for both), and resumeWhile's goroutine
	// writes Err while Interactive/vm.Attach write the same terminal
	// writers. Production Out is a OnceWriter (its own mutex) and Err is
	// os.Stderr (safe, atomic per Write on regular files/pipes, but a
	// bytes.Buffer sink in tests/simulators is not); funnel every
	// concurrent sink through errWriter/outWriter so the lock is the one
	// guard regardless of the injected writer. Sequential Fprintf(a.Out/
	// a.Err) call sites stay unlocked by convention (one goroutine owns
	// them); only the concurrent sites below use the helpers. step/
	// reconnecting/Log route here too: soleLaunch (called from Provision
	// via Env.BootTailcat) and backend Env.Log writes can run while a
	// step holds the lock, and the reconnect notice fires while
	// resumeWhile writes from its loop goroutine.
	writeMu sync.Mutex
	Store   session.Store
	// storeFromEnv marks Store as session.DefaultStore() (production
	// Main): only then does a relative XDG_STATE_HOME fail commands,
	// since an explicitly injected Store (tests, simulators) is the
	// operator's chosen location regardless of env.
	storeFromEnv bool
	// realOut marks Out as the process stdout (production Main, which
	// wraps it in a OnceWriter): the launch terminal check keys on this
	// instead of comparing Out to os.Stdout, which the wrapper breaks.
	// Injected writers (tests, simulators) leave it false and skip the
	// check, as they did when Out was a buffer.
	realOut bool
	// Now is the wall clock for session timestamps and ages; nil uses time.Now.
	// A simulator fixes it so every persisted instant in a run derives from one
	// instant; the monotonic timers (retry, poll, keepalive) still use real time
	// unless their own seam is set, so this alone does not replay a whole run.
	Now func() time.Time
	// TopicReader supplies ntfy-topic entropy; nil uses crypto/rand (production,
	// via backend.Env). A simulator passes a seeded reader so the topic (and thus
	// the cloud prompt's topic URL) reproduces; never wire a seeded reader in production.
	TopicReader io.Reader
	// KeyReader supplies deploy-key entropy; nil uses crypto/rand (production).
	// Same simulation-only contract as TopicReader: a seeded reader replays the
	// keypair, a predictable one in production would hand the repo to anyone
	// who guesses the seed, so production wiring never sets it.
	KeyReader io.Reader
	// Sleep waits between `wait` polls; nil uses a real timer. A simulator sets
	// it to advance virtual time; ctx cancellation still wins in both paths.
	// It also drives every retry backoff that goes through retry.Do with the
	// wiring in dispatch/prepare/rm/update: GitHub API and release downloads
	// (github.Client.WithSleep), SSH dial (vm.DialSleep) and the grok Connect
	// RPC (backend.SetRPCSleep), so a seeded run's whole attempt sequence —
	// not just the poll loop — replays on virtual time.
	Sleep func(ctx context.Context, d time.Duration) error
}

// syncWriter serializes concurrent writes to a shared sink. ssh copies
// stdout/stderr from separate goroutines, so passing one raw writer for
// both (as setup/rollback did with a.Err) races its internal state.
type syncWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (s syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// errWriter returns a.Err guarded for concurrent SSH-copy writes.
func (a *App) errWriter() io.Writer {
	if a.Err == nil {
		return io.Discard
	}
	return syncWriter{mu: &a.writeMu, w: a.Err}
}

// writeErrLocked writes s to a.Err under writeMu. resumeWhile's goroutine
// and streamCmd's SSH copy can both reach a.Err concurrently; the lock
// keeps a non-goroutine-safe sink (bytes.Buffer) from corrupting.
// streamCmd routes its copy through errWriter (this same lock) so the two
// paths serialize against each other, not just within themselves.
func (a *App) writeErrLocked(s string) {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	fmt.Fprint(a.Err, s)
}

// now returns the App clock, defaulting to the real wall clock.
func (a *App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

// sleep waits d through App.Sleep, or a real timer when unset.
func (a *App) sleep(ctx context.Context, d time.Duration) error {
	if a.Sleep != nil {
		return a.Sleep(ctx, d)
	}
	return retry.Sleep(ctx, d)
}

// Main runs one command line and returns the process exit status.
func Main(version string, args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	outW := textbound.NewOnceWriter(os.Stdout)
	a := &App{Version: version, Out: outW, Err: os.Stderr, Store: session.DefaultStore(), storeFromEnv: true, realOut: true}
	err := a.dispatch(ctx, args)
	var code exitCode
	var uerr usageError
	switch {
	case err == nil:
		// Data that never reached stdout (closed fd, full disk) must not
		// read as success: help, version, ls and friends ignore their
		// Fprint errors, so the recorder is the only witness. A command
		// that already failed keeps its own code/message above this.
		if werr := outW.Err(); werr != nil {
			fmt.Fprintln(a.Err, "rvm-gauntlet: write stdout:", textbound.SingleLine(textbound.RedactFSErr(werr).Error()))
			return 1
		}
		// A command that swallowed cancellation into success (status/ls
		// render their cancelled probes as "unknown" and return nil) must
		// still read as interrupted, per the EXIT STATUS contract above:
		// 130 on Ctrl-C/SIGTERM, never a plain 0.
		if errors.Is(ctx.Err(), context.Canceled) {
			fmt.Fprintln(a.Err, "rvm-gauntlet: interrupted")
			return 130
		}
		return 0
	case errors.As(err, &code):
		return int(code)
	case errors.As(err, &uerr):
		if uerr.msg != "" {
			fmt.Fprintln(a.Err, "rvm-gauntlet:", textbound.SingleLine(textbound.RedactHome(uerr.msg)))
		}
		return 2
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(a.Err, "rvm-gauntlet: interrupted")
		return 130
	}
	fmt.Fprintln(a.Err, "rvm-gauntlet:", textbound.SingleLine(textbound.RedactHome(err.Error())))
	return 1
}

func (a *App) dispatch(ctx context.Context, args []string) error {
	// Mirror the injected sleep into the package-level retry seams (dial,
	// grok RPC) whose call sites carry no App/Env: a simulated run then
	// steps every retry backoff on virtual time, not just `wait` polls and
	// the GitHub client (wired per-construction with WithSleep). Nil in
	// production leaves the real timers in place.
	vm.SetDialSleep(a.Sleep)
	backend.SetRPCSleep(a.Sleep)
	backend.SetRPCNow(a.Now)
	backend.SetLockClock(a.Now, a.Sleep)
	cmd, rest := "", args
	if len(args) > 0 {
		cmd, rest = args[0], args[1:]
	}
	// A relative XDG_STATE_HOME names no state dir: fail every
	// store-backed command at startup (mirroring cacheDir's relative
	// rule) instead of silently using the home fallback store the
	// operator did not configure. Help/version/update need no store
	// (update reads only the cache dir, which fails on its own), and
	// doctor must stay runnable so it can report this line. The launch
	// path is not gated here: run() checks it after parseRunFlags, so a
	// --rvm-* usage error (exit 2) or --rvm-help wins over this one.
	if a.storeFromEnv && storeBackedCmd(cmd) && !isHelpArg(rest) && !anyHelpArg(rest) {
		if err := session.StateDirErr(); err != nil {
			return err
		}
	}
	switch cmd {
	case "attach", "logs", "status", "pull":
		if isHelpArg(rest) {
			a.cmdHelp(cmd)
			return nil
		}
		if !hasDoubleDash(rest) && isFlagArg(first(rest)) {
			return usageErrf("%s: unknown flag (see rvm-gauntlet %s --help)", cmd, cmd)
		}
		rest = stripDoubleDash(rest)
		if len(rest) > 1 {
			return usageErrf("%s: expected at most one session ID", cmd)
		}
		switch cmd {
		case "attach":
			return a.withSession(ctx, rest, func(s *session.Session) error { return a.attach(ctx, s) })
		case "logs":
			return a.withSession(ctx, rest, func(s *session.Session) error { return a.logs(ctx, s) })
		case "status":
			return a.withSession(ctx, rest, func(s *session.Session) error { return a.status(ctx, s) })
		default:
			return a.withSession(ctx, rest, func(s *session.Session) error { return a.pull(ctx, s) })
		}
	case "ssh":
		if !hasDoubleDash(rest) && isHelpArg(rest) {
			a.cmdHelp("ssh")
			return nil
		}
		return a.ssh(ctx, rest)
	case "wait":
		return a.wait(ctx, rest)
	case "ls", "list":
		if isHelpArg(rest) {
			a.cmdHelp(cmd)
			return nil
		}
		if !hasDoubleDash(rest) && len(rest) > 0 && isFlagArg(rest[0]) {
			return usageErrf("%s: unknown flag (see rvm-gauntlet %s --help)", cmd, cmd)
		}
		rest = stripDoubleDash(rest)
		if len(rest) > 0 {
			return usageErrf("%s takes no arguments", cmd)
		}
		return a.list(ctx)
	case "rm":
		return a.remove(ctx, rest)
	case "doctor":
		return a.doctor(ctx, rest)
	case "update", "upgrade":
		return a.update(ctx, rest)
	case "version", "--version", "-version":
		if isHelpArg(rest) {
			a.cmdHelp("version")
			return nil
		}
		if !hasDoubleDash(rest) && len(rest) > 0 && isFlagArg(rest[0]) {
			return usageErrf("%s: unknown flag (see rvm-gauntlet version --help)", cmd)
		}
		rest = stripDoubleDash(rest)
		if len(rest) > 0 {
			return usageErrf("%s takes no arguments", cmd)
		}
		fmt.Fprintln(a.Out, "rvm-gauntlet", a.Version)
		return nil
	case "help":
		if isHelpArg(rest) {
			a.help()
			return nil
		}
		afterDashDash := hasDoubleDash(rest)
		rest = stripDoubleDash(rest)
		if len(rest) > 1 {
			return usageErrf("help expects at most one command")
		}
		if len(rest) == 1 {
			if !afterDashDash && isFlagArg(rest[0]) {
				return usageErrf("help: unknown flag (see rvm-gauntlet --help)")
			}
			if rest[0] == "help" {
				a.help()
				return nil
			}
			if _, ok := cmdUsage[rest[0]]; ok {
				a.cmdHelp(rest[0])
				return nil
			}
			switch rest[0] {
			case "wait", "rm", "update", "upgrade":
				// Own a FlagSet: dispatch to the command's own --help so
				// `help CMD` matches `CMD --help` exactly.
				return a.dispatch(ctx, []string{rest[0], "--help"})
			default:
				return usageErrf("unknown command (see rvm-gauntlet --help)")
			}
		}
		a.help()
		return nil
	case "-h", "--h", "-help", "--help":
		if len(rest) == 0 {
			a.help()
			return nil
		}
		return a.dispatch(ctx, append([]string{"help"}, rest...))
	}
	if isHelpToken(cmd) {
		// --help=x here (bare spellings dispatched above): a value on a
		// boolean spelling. Refuse instead of forwarding a mistyped help
		// request to gauntlet as a launch flag.
		return usageErrf("%s takes no value (see rvm-gauntlet --help)", strings.SplitN(cmd, "=", 2)[0])
	}
	if isVersionToken(cmd) && cmd != "--version" && cmd != "-version" {
		// --version=x (or -version=x): a value on a boolean spelling, like
		// --rvm-detach=yes. Refuse here rather than forwarding it to
		// gauntlet, where nothing runs until a machine is up.
		return usageErrf("%s takes no value (see rvm-gauntlet version --help)", strings.SplitN(cmd, "=", 2)[0])
	}
	if sub, ok := dashedCommand(cmd); ok {
		return usageErrf("%s is not a flag; did you mean rvm-gauntlet %s?", cmd, sub)
	}
	return a.run(ctx, args)
}

// dashedCommands are the subcommands gauntlet has no flag for (it has --list,
// --version and --help), so a leading --rm or -status is a mistyped command
// and must not launch a machine with it as a gauntlet flag.
var dashedCommands = []string{"attach", "logs", "ssh", "status", "wait", "pull", "ls", "rm", "doctor", "update", "upgrade"}

// isVersionToken reports whether arg names the version spelling
// (--version/-version) with an optional "=value" attached.
func isVersionToken(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	return name == "--version" || name == "-version"
}

func dashedCommand(arg string) (string, bool) {
	name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
	if name == arg || !slices.Contains(dashedCommands, name) {
		return "", false
	}
	return name, true
}

// setUsage gives fs a Usage printing the command's usage line, its flag
// defaults and an optional trailing note. parseFlagsErr captures it into a
// buffer and replays it (adding the global header for help, not for errors).
func (a *App) setUsage(fs *flag.FlagSet, line, note string) {
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: %s\n\n", line)
		printFlagDefaults(fs)
		if note != "" {
			fmt.Fprintf(fs.Output(), "\n%s\n", note)
		}
	}
}

// printFlagDefaults is fs.PrintDefaults with long flags spelled --name, as
// every usage line documents them; flag.PrintDefaults renders -name, which
// reads as a different flag. One-letter names keep one dash.
func printFlagDefaults(fs *flag.FlagSet) {
	var buf bytes.Buffer
	orig := fs.Output()
	fs.SetOutput(&buf)
	fs.PrintDefaults()
	fs.SetOutput(orig)
	for _, line := range strings.SplitAfter(buf.String(), "\n") {
		if rest, ok := strings.CutPrefix(line, "  -"); ok && !strings.HasPrefix(rest, "-") {
			name := rest
			if i := strings.IndexAny(rest, " \t"); i >= 0 {
				name = rest[:i]
			}
			if len(name) > 1 {
				line = "  --" + rest
			}
		}
		fmt.Fprint(orig, line)
	}
}

// isHelpArg reports whether the first argument asks for help. "-help" is
// Go's flag-package spelling, accepted by the FlagSet commands (wait, rm,
// update) as well as the hand-parsed ones, so `CMD -help` helps everywhere
// instead of falling through to a launch.
func isHelpArg(args []string) bool {
	return len(args) > 0 && isHelpToken(args[0])
}

// storeBackedCmd reports whether cmd needs the session store (and thus
// the dispatch-time XDG_STATE_HOME gate). "-h"/"--help" spellings fall
// through to help dispatch; "--h"/"-h=..." land in the switch's help case
// via isHelpToken, so they are not listed here: a bare "--h" would
// resolve through anyHelpArg/rest or the help case instead.
func storeBackedCmd(cmd string) bool {
	switch cmd {
	case "attach", "logs", "status", "pull", "ssh", "wait", "ls", "list", "rm":
		return true
	}
	return false
}

// isHelpToken reports whether arg is a help spelling the FlagSet commands
// (wait, rm, update) treat as flag.ErrHelp: -h, --h, -help and --help,
// each with an optional "=value" the flag package discards before
// ErrHelp. The hand-parsed commands accept exactly that set, so
// `CMD --help=x` and `CMD --h` show help (stdout, exit 0) instead of a
// usage error on one command and help on another. "--helpfoo" and "-he"
// are not help spellings and stay ordinary flag arguments.
func isHelpToken(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	return name == "-h" || name == "--h" || name == "-help" || name == "--help"
}

// anyHelpArg reports whether any argument before a "--" terminator asks
// for help. The FlagSet commands (wait, rm, update) honor help tokens
// anywhere flags may appear; doctor matches that, so
// `doctor --rvm-backend=ssh --help` shows help instead of a misleading
// "takes only --rvm-* flags" error. Everything after "--" is an operand,
// never help. Commands with operands (status ID, ssh COMMAND) keep
// first-argument help only, so a later -h stays data.
func anyHelpArg(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if isHelpToken(arg) {
			return true
		}
	}
	return false
}

// isFlagArg reports whether arg looks like a flag: a leading "-" followed by
// at least one more character. A bare "-" is an ordinary argument (a bad
// session ID, or an extra argument), never a flag. "--" also qualifies, but
// callers strip it (stripDoubleDash) before checking what follows it.
func isFlagArg(arg string) bool { return len(arg) > 1 && arg[0] == '-' }

// hasDoubleDash reports whether args opens with the "--" terminator, after
// which no argument is a flag.
func hasDoubleDash(args []string) bool { return len(args) > 0 && args[0] == "--" }

// stripDoubleDash drops a leading "--" terminator, mirroring flag.FlagSet:
// the FlagSet subcommands (wait, rm, update) already accept it, so the
// hand-parsed ones do too.
func stripDoubleDash(args []string) []string {
	if hasDoubleDash(args) {
		return args[1:]
	}
	return args
}

// parseFlagsErr parses fs with output captured so help prints once to stdout
// (help=true, exit 0) and a parse error once to stderr as a usage error (exit 2).
// The flag package already writes the error line and usage into buf; Main
// would repeat the message, so the returned usageError carries empty text
// and Main prints only the "rvm-gauntlet: " prefix line suppressed below.
func (a *App) parseFlagsErr(fs *flag.FlagSet, args []string) (bool, error) {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(a.Out, usageHeader)
			fmt.Fprint(a.Out, buf.String())
			return true, nil
		}
		// Same "rvm-gauntlet: " prefix as every other error line; the
		// usage that follows keeps its own lines bare.
		fmt.Fprintf(a.Err, "rvm-gauntlet: %s", textbound.RedactHome(buf.String()))
		return false, usageError{""}
	}
	return false, nil
}

// launchProfiles are the names --rvm-profile takes: every profile but custom, which --rvm-profile-file selects.
func launchProfiles() []string {
	return slices.DeleteFunc(remote.Profiles(), func(p string) bool { return p == remote.ProfileCustom })
}

func (a *App) help() {
	fmt.Fprintf(a.Out, usage, strings.Join(backend.Names(), ", "), defaultBackend, strings.Join(launchProfiles(), ", "))
}

// withSession resolves the one optional ID argument a command takes.
func (a *App) withSession(ctx context.Context, args []string, fn func(*session.Session) error) error {
	if len(args) > 1 {
		return usageErrf("expected at most one session ID")
	}
	if id := first(args); id != "" && !session.ValidID(id) {
		return usageErrf("invalid session id")
	}
	s, err := a.resolve(ctx, first(args))
	if err != nil {
		return err
	}
	return fn(s)
}

// resolveCtxTop is the repo-top lookup resolve uses; a var so a test
// can prove the explicit-id path never pays it (nor hangs on it).
var resolveCtxTop = gitrepo.TopCtx

func (a *App) resolve(ctx context.Context, id string) (*session.Session, error) {
	// An explicit id needs no repo lookup at all: Load by id only. Skipping
	// the git call keeps a broken/hung git (or a cancelled ctx) from
	// blocking a command that already named its session.
	if id != "" {
		return a.Store.Resolve(id, "")
	}
	top, _ := resolveCtxTop(ctx) // outside a repo (or ctx done), fall back to the newest session
	return a.Store.Resolve(id, top)
}

func first(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// runFlags are the --rvm-* flags; everything else is forwarded to gauntlet.
type runFlags struct {
	backend, host      string
	message            string // extra instructions for a cloud agent's prompt
	detach, keep, help bool
	profile            string   // session.Profile: "" is gauntlet
	profileFile        string   // local script for the custom profile
	envFile            string   // local KEY=VALUE file uploaded for a script profile
	image              string   // container image a script profile runs in
	gauntlet           []string // arguments for the profile: gauntlet flags, or a script profile's args
}

// parseRunFlags takes --rvm-NAME and --rvm-NAME=VALUE (or --rvm-NAME VALUE for valued flags) anywhere
// on the line, up to a "--" after which everything is gauntlet's. An unknown --rvm- flag is an error,
// never forwarded. The backend name (env or flag) is normalized like a hostname: trimmed, then
// lower-cased — "SSH", "Grok", "AGY" are the same backends as "ssh", "grok", "agy", and rejecting
// them after the host check read as "--rvm-host is for the ssh backend, not SSH". Normalizing here
// (one place) also keeps the value recorded in the session file canonical, so session validation,
// doctor, and backend.New all see the same spelling.
func parseRunFlags(args []string) (runFlags, error) {
	f := runFlags{backend: foldBackendName(textbound.TrimEnvToken(os.Getenv("RVM_BACKEND")))}
	if f.backend == "" {
		f.backend = defaultBackend
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" { // the rest goes to gauntlet as given; gauntlet itself rejects a "--"
			f.gauntlet = append(f.gauntlet, args[i+1:]...)
			break
		}
		name, ok := strings.CutPrefix(arg, "--rvm-")
		if !ok {
			if near := nearRvmFlag(arg); near != "" {
				return f, usageErrf("%s is not a flag; did you mean --%s?", strings.SplitN(arg, "=", 2)[0], near)
			}
			f.gauntlet = append(f.gauntlet, arg)
			continue
		}
		name, val, hasVal := strings.Cut(name, "=")
		value := func() (string, error) {
			var v string
			if hasVal {
				v = val
			} else {
				if i+1 >= len(args) {
					return "", usageErrf("--rvm- flag needs a value")
				}
				i++
				v = args[i]
			}
			// Backend/host are tokens, not paths: Unicode-space padding
			// and a BOM (editor/Windows clipboard) trim like ASCII does.
			// A host never legitimately starts with a Unicode space.
			v = textbound.TrimEnvToken(v)
			if v == "" {
				return "", usageErrf("--rvm- flag needs a value")
			}
			if name == "backend" {
				v = foldBackendName(v)
			}
			return v, nil
		}
		boolean := func(dst *bool) error {
			if hasVal {
				return usageErrf("--rvm- flag takes no value")
			}
			*dst = true
			return nil
		}
		var err error
		switch name {
		case "backend":
			f.backend, err = value()
		case "host":
			f.host, err = value()
		case "message":
			if f.message, err = value(); err == nil {
				if verr := backend.ValidateMessage(f.message); verr != nil {
					err = usageErrf("--rvm-message: %v", verr)
				}
			}
		case "detach":
			err = boolean(&f.detach)
		case "profile":
			if f.profile, err = value(); err == nil {
				switch {
				case f.profile == remote.ProfileGauntlet:
					f.profile = ""
				case f.profile == remote.ProfileCustom || !remote.KnownProfile(f.profile):
					err = usageErrf("unknown --rvm-profile; use one of %s, or --rvm-profile-file", strings.Join(launchProfiles(), ", "))
				}
			}
		case "profile-file":
			f.profileFile, err = value()
		case "env-file":
			f.envFile, err = value()
		case "image":
			if f.image, err = value(); err == nil && !session.ValidImage(f.image) {
				err = usageErrf("--rvm-image: not a container image reference")
			}
		case "keep":
			err = boolean(&f.keep)
		case "help":
			err = boolean(&f.help)
		default:
			if near := nearRvmFlag("--rvm-" + name); near != "" {
				err = usageErrf("unknown --rvm- flag; did you mean --%s?", near)
			} else {
				err = usageErrf("unknown --rvm- flag (see rvm-gauntlet --rvm-help)")
			}
		}
		if err != nil {
			return f, err
		}
	}
	if f.help {
		return f, nil // help wins over the host/backend cross-check below: nothing runs
	}
	if f.profileFile != "" {
		if f.profile != "" {
			return f, usageErrf("--rvm-profile and --rvm-profile-file are exclusive")
		}
		f.profile = remote.ProfileCustom
	}
	script := f.profile != "" && f.profile != remote.ProfileShell
	if f.profile == remote.ProfileShell && len(f.gauntlet) != 0 {
		return f, usageErrf("--rvm-profile=shell takes no arguments")
	}
	if !script && (f.envFile != "" || f.image != "") {
		return f, usageErrf("--rvm-env-file and --rvm-image are for script profiles, not gauntlet or shell")
	}
	if f.host != "" && f.backend != "ssh" {
		return f, usageErrf("--rvm-host is for the ssh backend only")
	}
	if f.message != "" && f.backend == "ssh" {
		return f, usageErrf("--rvm-message is for cloud backends; the ssh backend has no agent to read it")
	}
	return f, nil
}

// rvmFlags are the --rvm- flag names, for catching a mistyped one before it reaches gauntlet,
// which rejects it only after the machine is up and its dependencies are installed.
var rvmFlags = []string{"rvm-backend", "rvm-host", "rvm-detach", "rvm-keep", "rvm-profile", "rvm-profile-file", "rvm-env-file", "rvm-image", "rvm-message", "rvm-help"}

// rvmTypoDistance is how many single-character edits from an --rvm- flag name still read
// as a typo of it. No gauntlet flag is within 3 edits of one (checked against gauntlet's
// goldenFlagNames, 95 flags, 2026-12-08).
const rvmTypoDistance = 2

// nearRvmFlag returns the --rvm- flag arg is a typo of, "" when it is not one.
func nearRvmFlag(arg string) string {
	name := strings.TrimLeft(strings.SplitN(arg, "=", 2)[0], "-")
	if name == strings.SplitN(arg, "=", 2)[0] {
		return "" // not a flag
	}
	// Case-fold before measuring: "--RVM-BACKEND" is the same mistyped flag
	// as "--rvm-bakend", but rune Levenshtein counted 8 case edits for it
	// and forwarded it to gauntlet, which rejects it only after the
	// machine is up (the failure this check exists to prevent). Folding
	// keeps every gauntlet flag the case-sensitive distance already
	// cleared: none folds within the threshold either.
	name = foldBackendName(name)
	for _, f := range rvmFlags {
		if editDistance(name, f) <= rvmTypoDistance {
			return f
		}
	}
	return ""
}

// editDistance is the Levenshtein distance between a and b, by rune:
// a mistyped flag's accented letter is one wrong character, not two
// wrong bytes, so a two-accent near miss still reads as the typo it is.
// Inputs are NFC-normalized first: an NFD accent is base+combining-mark
// (2 runes), so "--rvm-m\u00ebss\u00e4ge" spelled NFD counted 4 edits
// and lost its suggestion where the NFC spelling counted 2.
func editDistance(a, b string) int {
	ra, rb := []rune(norm.NFC.String(a)), []rune(norm.NFC.String(b))
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	// One reused row instead of one allocation per input rune: cur[j] is
	// fully overwritten for j>=1 and cur[0] per i, and prev/cur swap roles
	// each row, so the result is identical to allocating per row.
	cur := make([]int, len(rb)+1)
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// foldBackendName canonicalizes a backend name (env or flag) for the closed
// ASCII set backend registers: NFC + full case folding. strings.ToLower
// alone leaves fold-equal confusables unfolded — a name beginning with long s
// stays unfolded — so that spelling failed as unknown backend while "SSH" worked.
// cases.Fold maps long-s to s, sharp-s to ss, Kelvin sign to k; NFC
// collapses NFD spellings. No NFKC: fullwidth forms stay unknown, a
// different token, not a case variant.
func foldBackendName(s string) string {
	// ASCII fast path: NFC is identity on ASCII and cases.Fold is plain
	// lower-casing there (no long-s/ß/Kelvin expansions — those are
	// non-ASCII), identical to the general path below. Backend names
	// are ASCII in every real invocation, and nearRvmFlag folds every
	// gauntlet arg, so avoiding Fold's per-call caser allocation here
	// matters; the general path still handles the confusable spellings.
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(s)
	}
	return cases.Fold().String(norm.NFC.String(s))
}

func (f runFlags) options() map[string]string { return map[string]string{"host": f.host} }

// backendFor rebuilds a session's backend from what the session recorded.
func backendFor(s *session.Session) (backend.Backend, error) {
	opts := map[string]string{}
	if s.Transport == session.TransportSSH {
		host := s.Addr
		if s.User != "" {
			host = s.User + "@" + host
		}
		opts["host"] = host
	}
	return backend.New(s.Backend, opts)
}

// sessionDirPath is the session's directory on the machine (~/... form).
func sessionDirPath(s *session.Session) string {
	return strings.ReplaceAll(remote.SessionDir, "{id}", s.ID)
}

// qSessionDir is sessionDirPath shell-quoted for the remote login shell; IDs come from session
// state, so they must never reach a remote command unquoted. Paths handed to vm.Upload stay
// raw: Upload quotes them itself.
func qSessionDir(s *session.Session) string { return remote.Path(sessionDirPath(s)) }

// tmuxTarget names the run's tmux session exactly (=), quoted because zsh expands a leading = and the
// remote login shell may be zsh.
func tmuxTarget(s *session.Session) string { return remote.Quote("=rvm-" + s.ID) }

// cacheDir holds verified release downloads. XDG_CACHE_HOME is a path
// env (ASCII trim only, like XDG_STATE_HOME/RVM_SSH_KEY: a leading
// Unicode space is a real path character, never packet-trimmed away)
// and is handled here rather than by os.UserCacheDir: a blank one
// counts as unset (see DefaultStore for the same rule), while
// UserCacheDir treats a padded or blank value as a relative path and
// errors.
func cacheDir() (string, error) {
	if d := strings.Trim(os.Getenv("XDG_CACHE_HOME"), " \t\r\n"); d != "" {
		if !filepath.IsAbs(d) {
			return "", fmt.Errorf("path in $XDG_CACHE_HOME is relative")
		}
		return filepath.Join(d, "rvm-gauntlet"), nil
	}
	if _, set := os.LookupEnv("XDG_CACHE_HOME"); set {
		// Blank counts as unset, but os.UserCacheDir would still see the
		// raw blank value and call it relative; use the platform default.
		// textbound.HomeDir also rejects a ("", nil) empty home, which would
		// otherwise yield a cwd-relative ".cache/rvm-gauntlet".
		home, err := textbound.HomeDir()
		if err != nil {
			return "", err
		}
		switch runtime.GOOS {
		case "darwin":
			return filepath.Join(home, "Library", "Caches", "rvm-gauntlet"), nil
		case "windows":
			if d := strings.Trim(os.Getenv("LocalAppData"), " \t\r\n"); d != "" && filepath.IsAbs(d) {
				return filepath.Join(d, "rvm-gauntlet"), nil
			}
		}
		return filepath.Join(home, ".cache", "rvm-gauntlet"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "rvm-gauntlet"), nil
}

func (a *App) step(format string, args ...any) {
	// args include operator/network text (tags, workdirs); a raw embedded
	// newline/escape must not forge a second log line or repaint the terminal.
	a.writeErrLocked(fmt.Sprintf("%s\n", "==> "+textbound.SingleLine(textbound.RedactHome(fmt.Sprintf(format, args...)))))
}
