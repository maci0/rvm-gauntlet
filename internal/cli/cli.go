// Package cli implements the sortie commands: dispatch, flag parsing,
// launch/rollback, and every subcommand. It is the top layer: it imports
// every lower package and no lower package imports it.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/gitrepo"
	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/retry"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

// defaultBackend is used when neither --backend nor SORTIE_BACKEND names one.
const defaultBackend = "grok"

// usageHeader is the first line of usage, repeated at the top of per-command help.
const usageHeader = "sortie: start a remote machine and run a launch profile on it over SSH\n"

const usage = `sortie: start a remote machine and run a launch profile on it over SSH

EXAMPLES
  sortie up -- review -r project       run gauntlet on this repo's branch, attached
  sortie up --profile=shell            a disposable VM with a shell
  sortie up --profile=k0s --env-file=k0s.env --detach
                                       join a k0s cluster as a worker

USAGE
  sortie up [flags] [-- ARGS...]       start a machine, run a profile, attach (see up --help)
  sortie attach [ID]                   reattach to the run (detach: Ctrl-b d)
  sortie logs [ID]                     follow the run log
  sortie ssh [ID] [COMMAND...]         shell, or one command, on the machine
  sortie status [ID]                   machine state and whether the profile still runs
  sortie wait [--interval DUR] [ID]    block until the profile exits; exit with its status
  sortie pull [ID]                     fetch a gauntlet run's commits and uncommitted work (sortie-ID/wip)
  sortie ls|list                       list sessions, machine state and installed versions
  sortie rm [--force] [ID | --all]     stop the run, release the machine, delete its deploy key
  sortie prune                         forget stopped Grok sessions and delete their deploy keys
  sortie doctor [--backend=NAME] [--host=HOST]
                                       check local prerequisites for a backend
  sortie update [--check]              replace this binary with the latest checksum-verified release
  sortie version|--version|-version    print the version
  sortie schema [COMMAND]              print the capability document (clispec.dev, JSON)
  sortie help [COMMAND]                show help for the whole CLI or one command

ID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one.

GLOBAL FLAGS (before the command)
  -o, --output=FMT     auto, text or json (default auto, which is text); json prints one JSON
                       document on stdout and reports an error as a JSON line on stderr

ENVIRONMENT
  SORTIE_BACKEND       default backend (grok, agy or ssh, case-insensitive; default grok)
  SORTIE_SSH_KEY       SSH private key (default ~/.ssh/id_ed25519); for cloud backends it must be
                       unencrypted (its public half is derived from it), for ssh, ssh-agent keys
                       (SSH_AUTH_SOCK) are offered too
  SSH_AUTH_SOCK        ssh-agent socket for the ssh backend; ignored for cloud backends
                       (a relative value is an error: absolute path only)
  MICROAGENT_CONFIG    microagent config to copy to the machine (default ~/.microagent/config.toml)
  GH_TOKEN, GITHUB_TOKEN
                       GitHub token, else the gh CLI's
  XDG_STATE_HOME       sessions live in $XDG_STATE_HOME/sortie (default
                       ~/.local/state/sortie; a relative value is an error)
  XDG_CACHE_HOME       release downloads cache (default: os.UserCacheDir + /sortie,
                       i.e. ~/.cache/sortie on Linux, ~/Library/Caches/sortie on macOS;
                       on Windows, $LocalAppData/sortie when XDG_CACHE_HOME is blank;
                       a relative XDG_CACHE_HOME is an error, a relative LocalAppData is ignored)
  TERM                 terminal type sent to the machine (default xterm-256color when unset
                       or containing whitespace/controls)

EXIT STATUS
  0    success; wait and ssh also exit 0 when the remote command exits 0
  1    an error (see the message on stderr); doctor uses it for a failed check
  2    a usage error: a bad flag or argument, before anything ran
  3    update --check: a newer release is available
  130  interrupted (Ctrl-C or SIGTERM)
  Any other code comes only from wait or ssh, mirroring the remote exit status.

Docs and issues: https://github.com/maci0/sortie
`

// upUsage is up's help; its verbs are the backend names, the default backend and the profile names.
const upUsage = `Usage: sortie up [flags] [-- ARGS...]

Start a machine, run a launch profile on it, and attach. ARGS go to the profile: gauntlet's flags
for the gauntlet profile, or a script profile's own arguments.

  --backend=NAME       %s (default: $SORTIE_BACKEND, else %s)
  --host=[USER@]HOST[:PORT]
                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts
  --profile=NAME       what runs on the machine: %s (default gauntlet);
                       shell opens a shell, the rest run a script
  --profile-file=PATH  run your own script (needs a #! line), like cloud-init user data
  --env-file=PATH      NAME=VALUE lines exported to a script profile; uploaded over SSH
                       (mode 600), so join tokens never reach the agent prompt or argv
  --image=REF          run the script profile in this container image (docker on the machine,
                       privileged, host network)
  --detach             start the run but do not attach
  --keep               keep a cloud VM alive after the profile exits
  --message=TEXT       extra instructions for a cloud agent, carried out after it installs the
                       repository's dependencies and before the profile starts (no secrets: the
                       provider receives it in the agent's prompt)
  -h, --help           show this help
`

// cmdUsage holds per-command help for commands without their own flag.FlagSet:
// one "Usage: ..." line plus a short note, printed by every help path
// (CMD --help, CMD -h, help CMD) instead of the whole global text. wait, rm
// and update keep their FlagSet usage (with global header) as the single
// source, so the flag defaults cannot drift; up and doctor parse their flags
// by hand, so their entries list them.
var cmdUsage = map[string]string{
	"up":      upUsage,
	"attach":  "Usage: sortie attach [ID]\n\nID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one. Needs a terminal; detach with Ctrl-b d.\n",
	"logs":    "Usage: sortie logs [ID]\n\nFollow the run log. ID defaults as for attach.\n",
	"status":  "Usage: sortie status [ID]\n\nMachine state and whether the profile still runs. ID defaults as for attach.\n",
	"pull":    "Usage: sortie pull [ID]\n\nFetch a gauntlet run's commits and uncommitted work (sortie-ID/wip). ID defaults as for attach.\n",
	"ssh":     "Usage: sortie ssh [ID] [COMMAND...]\n\nShell, or one command, on the machine (in the checkout for the gauntlet profile). The first argument is a session ID when one with that name exists. A shell needs a terminal; COMMAND exits with the remote command's status.\n",
	"ls":      "Usage: sortie ls\n\nList sessions: machine state (running, finished, stopped, refused, failed, unknown), deploy key, and versions: the sortie that launched it, and the gauntlet and microagent installed on it, read from each running machine (the last ones read for a stopped one; n/a where none was recorded, as for profiles without gauntlet).\n",
	"list":    "Usage: sortie list\n\nList sessions: machine state (running, finished, stopped, refused, failed, unknown), deploy key, and versions: the sortie that launched it, and the gauntlet and microagent installed on it, read from each running machine (the last ones read for a stopped one; n/a where none was recorded, as for profiles without gauntlet).\n",
	"prune":   "Usage: sortie prune\n\nForget archived or cancelled Grok sessions and delete their deploy keys. Saved logs are preserved.\n",
	"doctor":  "Usage: sortie doctor [flags]\n\n  --backend=NAME       %s (default: $SORTIE_BACKEND, else %s)\n  --host=[USER@]HOST[:PORT]\n                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts\n  -h, --help           show this help\n\nCheck local prerequisites for a backend without starting anything.\n",
	"version": "Usage: sortie version|--version|-version\n\nPrint the version.\n",
	"schema":  "Usage: sortie schema [COMMAND]\n\nPrint the capability document (https://clispec.dev, version " + clispecVersion + ") as JSON: commands, arguments, output fields, error kinds and exit codes. With COMMAND, only that command's entry. Needs no network, credentials, or session store.\n",
}

// cmdHelp prints per-command help: the global header plus cmdUsage[cmd].
// up's and doctor's entries carry usage format verbs (backend names, default, profiles).
func (a *App) cmdHelp(cmd string) {
	text, ok := cmdUsage[cmd]
	if !ok {
		a.help()
		return
	}
	fmt.Fprint(a.Out, usageHeader)
	switch cmd {
	case "up":
		fmt.Fprintf(a.Out, text, strings.Join(backend.Names(), ", "), defaultBackend, strings.Join(launchProfiles(), ", "))
	case "doctor":
		fmt.Fprintf(a.Out, text, strings.Join(backend.Names(), ", "), defaultBackend)
	default:
		fmt.Fprint(a.Out, text)
	}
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
	// json is set by -o json: data commands print JSON and Main reports errors as a JSON envelope.
	json bool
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
	return a.exit(ctx, a.dispatch(ctx, args), outW.Err())
}

// exit reports err, or a failed stdout write (werr), and returns the process exit status.
func (a *App) exit(ctx context.Context, err, werr error) int {
	var code exitCode
	switch {
	case err == nil:
		// Data that never reached stdout (closed fd, full disk) must not
		// read as success: help, version, ls and friends ignore their
		// Fprint errors, so the recorder is the only witness. A command
		// that already failed keeps its own code/message below.
		if werr != nil {
			return a.report(kindIO, 1, "write stdout: "+textbound.RedactFSErr(werr).Error())
		}
		// A command that swallowed cancellation into success (status/ls
		// render their cancelled probes as "unknown" and return nil) must
		// still read as interrupted: 130 on Ctrl-C/SIGTERM, never a plain 0.
		if errors.Is(ctx.Err(), context.Canceled) {
			return a.report(kindInterrupted, 130, "interrupted")
		}
		return 0
	case errors.As(err, &code):
		// A remote exit status (wait, ssh) or an outcome: no error to report.
		return int(code)
	}
	kind, exit := errorKindOf(err)
	msg := err.Error()
	switch {
	case kind == kindInterrupted:
		msg = "interrupted"
	case kind == kindUsage && msg == "":
		// The flag package already printed the problem.
		if !a.json {
			return exit
		}
		msg = "invalid arguments (see sortie --help)"
	}
	return a.report(kind, exit, msg)
}

// report prints an error on stderr, as one sanitized line in text mode or as the JSON error
// envelope under -o json, and returns exit.
func (a *App) report(kind string, exit int, msg string) int {
	msg = textbound.SingleLine(textbound.RedactHome(msg))
	if !a.json {
		fmt.Fprintln(a.Err, "sortie:", msg)
		return exit
	}
	type envelope struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	}
	b, err := json.Marshal(struct {
		Error envelope `json:"error"`
	}{envelope{kind, msg}})
	if err != nil { // two strings always marshal; keep the text line if that ever changes
		fmt.Fprintln(a.Err, "sortie:", msg)
		return exit
	}
	fmt.Fprintln(a.Err, string(b))
	return exit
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
	args, err := a.parseGlobalFlags(args)
	if err != nil {
		return err
	}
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
	// --sortie-* usage error (exit 2) or --sortie-help wins over this one.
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
			return usageErrf("%s: unknown flag (see sortie %s --help)", cmd, cmd)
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
	case "ls", "list", "prune":
		if isHelpArg(rest) {
			a.cmdHelp(cmd)
			return nil
		}
		if !hasDoubleDash(rest) && len(rest) > 0 && isFlagArg(rest[0]) {
			return usageErrf("%s: unknown flag (see sortie %s --help)", cmd, cmd)
		}
		rest = stripDoubleDash(rest)
		if len(rest) > 0 {
			return usageErrf("%s takes no arguments", cmd)
		}
		if cmd == "prune" {
			return a.prune(ctx)
		}
		return a.list(ctx)
	case "rm":
		return a.remove(ctx, rest)
	case "doctor":
		return a.doctor(ctx, rest)
	case "update":
		return a.update(ctx, rest)
	case "version", "--version", "-version":
		if isHelpArg(rest) {
			a.cmdHelp("version")
			return nil
		}
		if !hasDoubleDash(rest) && len(rest) > 0 && isFlagArg(rest[0]) {
			return usageErrf("%s: unknown flag (see sortie version --help)", cmd)
		}
		rest = stripDoubleDash(rest)
		if len(rest) > 0 {
			return usageErrf("%s takes no arguments", cmd)
		}
		if a.json {
			return a.emit(struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			}{"sortie", a.Version})
		}
		fmt.Fprintln(a.Out, "sortie", a.Version)
		return nil
	case "schema":
		if isHelpArg(rest) {
			a.cmdHelp("schema")
			return nil
		}
		if !hasDoubleDash(rest) && len(rest) > 0 && isFlagArg(rest[0]) {
			return usageErrf("schema: unknown flag (see sortie schema --help)")
		}
		return a.schema(rest)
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
				return usageErrf("help: unknown flag (see sortie --help)")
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
			case "wait", "rm", "update":
				// Own a FlagSet: dispatch to the command's own --help so
				// `help CMD` matches `CMD --help` exactly.
				return a.dispatch(ctx, []string{rest[0], "--help"})
			default:
				return usageErrf("unknown command (see sortie --help)")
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
	case "up":
		return a.run(ctx, rest)
	case "":
		a.help()
		return nil
	}
	if name, _, _ := strings.Cut(cmd, "="); isHelpToken(cmd) || name == "--version" || name == "-version" {
		return usageErrf("%s takes no value (see sortie --help)", name) // the bare spellings are dispatched above
	}
	return usageErrf("unknown command (see sortie --help)")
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

// flagDescCol is the column flag descriptions start in, in every command's help.
const flagDescCol = 23

// printFlagDefaults lists fs's flags in the layout of up's and doctor's help: --name=VALUE, the
// description at flagDescCol, a one-letter flag whose usage is "short for --NAME" folded into
// that flag's line, then -h, --help.
func printFlagDefaults(fs *flag.FlagSet) {
	out := fs.Output()
	shorts := map[string]string{} // long name -> one-letter alias
	fs.VisitAll(func(f *flag.Flag) {
		if long, ok := strings.CutPrefix(f.Usage, "short for --"); ok && len(f.Name) == 1 {
			shorts[long] = f.Name
		}
	})
	line := func(left, desc string) {
		if left = "  " + left; len(left)+2 > flagDescCol {
			fmt.Fprintln(out, left)
			left = ""
		}
		fmt.Fprintf(out, "%-*s%s\n", flagDescCol, left, desc)
	}
	fs.VisitAll(func(f *flag.Flag) {
		if long, ok := strings.CutPrefix(f.Usage, "short for --"); ok && shorts[long] == f.Name {
			return
		}
		value, desc := flag.UnquoteUsage(f)
		left := "--" + f.Name
		if value != "" {
			left += "=" + strings.ToUpper(value)
		}
		if s := shorts[f.Name]; s != "" {
			left = "-" + s + ", " + left
		}
		if value != "" && f.DefValue != "" && f.DefValue != "0" {
			desc += " (default " + f.DefValue + ")"
		}
		line(left, desc)
	})
	line("-h, --help", "show this help")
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
	case "attach", "logs", "status", "pull", "ssh", "wait", "ls", "list", "rm", "prune":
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
// `doctor --sortie-backend=ssh --help` shows help instead of a misleading
// "takes only --sortie-* flags" error. Everything after "--" is an operand,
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
// and Main prints only the "sortie: " prefix line suppressed below.
func (a *App) parseFlagsErr(fs *flag.FlagSet, args []string) (bool, error) {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(a.Out, usageHeader)
			fmt.Fprint(a.Out, buf.String())
			return true, nil
		}
		// Same "sortie: " prefix as every other error line; the
		// usage that follows keeps its own lines bare.
		fmt.Fprintf(a.Err, "sortie: %s", textbound.RedactHome(buf.String()))
		return false, usageError{""}
	}
	return false, nil
}

// launchProfiles are the names --sortie-profile takes: every profile but custom, which --sortie-profile-file selects.
func launchProfiles() []string {
	return slices.DeleteFunc(remote.Profiles(), func(p string) bool { return p == remote.ProfileCustom })
}

func (a *App) help() {
	fmt.Fprint(a.Out, usage)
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

// runFlags are up's flags; the arguments after "--" go to the profile.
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

// parseRunFlags takes --NAME and --NAME=VALUE (or --NAME VALUE for valued flags) in any order, and
// -h/--help, up to a "--" after which everything goes to the profile. Any other argument before "--"
// is a usage error, so a mistyped flag fails before a machine starts instead of reaching the profile.
// The backend name (env or flag) is normalized like a hostname: trimmed, then case-folded, so "SSH"
// and "ssh" are one backend and the session file records the canonical spelling.
func parseRunFlags(args []string) (runFlags, error) {
	f := runFlags{backend: foldBackendName(textbound.TrimEnvToken(os.Getenv("SORTIE_BACKEND")))}
	if f.backend == "" {
		f.backend = defaultBackend
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			f.gauntlet = append(f.gauntlet, args[i+1:]...)
			break
		}
		if isHelpToken(arg) {
			f.help = true
			continue
		}
		name, ok := strings.CutPrefix(arg, "--")
		if !ok || name == "" {
			// The argument is not echoed: it may be free-form text meant for the profile.
			return f, usageErrf("unexpected argument; profile arguments go after -- (see sortie up --help)")
		}
		name, val, hasVal := strings.Cut(name, "=")
		value := func() (string, error) {
			var v string
			if hasVal {
				v = val
			} else {
				if i+1 >= len(args) {
					return "", usageErrf("--%s needs a value", name)
				}
				i++
				v = args[i]
			}
			// Backend/host are tokens, not paths: Unicode-space padding
			// and a BOM (editor/Windows clipboard) trim like ASCII does.
			// A host never legitimately starts with a Unicode space.
			v = textbound.TrimEnvToken(v)
			if v == "" {
				return "", usageErrf("--%s needs a value", name)
			}
			if name == "backend" {
				v = foldBackendName(v)
			}
			return v, nil
		}
		boolean := func(dst *bool) error {
			if hasVal {
				return usageErrf("--%s takes no value", name)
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
					err = usageErrf("--message: %v", verr)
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
					err = usageErrf("unknown --profile; use one of %s, or --profile-file", strings.Join(launchProfiles(), ", "))
				}
			}
		case "profile-file":
			f.profileFile, err = value()
		case "env-file":
			f.envFile, err = value()
		case "image":
			if f.image, err = value(); err == nil && !session.ValidImage(f.image) {
				err = usageErrf("--image: not a container image reference")
			}
		case "keep":
			err = boolean(&f.keep)
		default:
			err = usageErrf("unknown flag (see sortie up --help)") // not echoed: the name may be free-form text
		}
		if err != nil {
			return f, err
		}
	}
	if f.help {
		return f, nil // help wins over the cross-checks below: nothing runs
	}
	if f.profileFile != "" {
		if f.profile != "" {
			return f, usageErrf("--profile and --profile-file are exclusive")
		}
		f.profile = remote.ProfileCustom
	}
	script := f.profile != "" && f.profile != remote.ProfileShell
	if f.profile == remote.ProfileShell && len(f.gauntlet) != 0 {
		return f, usageErrf("--profile=shell takes no arguments")
	}
	if !script && (f.envFile != "" || f.image != "") {
		return f, usageErrf("--env-file and --image are for script profiles, not gauntlet or shell")
	}
	if f.host != "" && f.backend != "ssh" {
		return f, usageErrf("--host is for the ssh backend only")
	}
	if f.message != "" && f.backend == "ssh" {
		return f, usageErrf("--message is for cloud backends; the ssh backend has no agent to read it")
	}
	return f, nil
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
	// are ASCII in every real invocation, so the fast path skips Fold's
	// per-call caser allocation; the general path still handles the confusable spellings.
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
func tmuxTarget(s *session.Session) string { return remote.Quote("=sortie-" + s.ID) }

// cacheDir holds verified release downloads. XDG_CACHE_HOME is a path
// env (ASCII trim only, like XDG_STATE_HOME/SORTIE_SSH_KEY: a leading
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
		return filepath.Join(d, "sortie"), nil
	}
	if _, set := os.LookupEnv("XDG_CACHE_HOME"); set {
		// Blank counts as unset, but os.UserCacheDir would still see the
		// raw blank value and call it relative; use the platform default.
		// textbound.HomeDir also rejects a ("", nil) empty home, which would
		// otherwise yield a cwd-relative ".cache/sortie".
		home, err := textbound.HomeDir()
		if err != nil {
			return "", err
		}
		switch runtime.GOOS {
		case "darwin":
			return filepath.Join(home, "Library", "Caches", "sortie"), nil
		case "windows":
			if d := strings.Trim(os.Getenv("LocalAppData"), " \t\r\n"); d != "" && filepath.IsAbs(d) {
				return filepath.Join(d, "sortie"), nil
			}
		}
		return filepath.Join(home, ".cache", "sortie"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "sortie"), nil
}

func (a *App) step(format string, args ...any) {
	// args include operator/network text (tags, workdirs); a raw embedded
	// newline/escape must not forge a second log line or repaint the terminal.
	a.writeErrLocked(fmt.Sprintf("%s\n", "==> "+textbound.SingleLine(textbound.RedactHome(fmt.Sprintf(format, args...)))))
}
