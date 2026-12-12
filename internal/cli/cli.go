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
  sortie run gauntlet review -r project
                                       run gauntlet on this repo's branch, attached
  sortie run shell                     a disposable VM with a shell
  sortie run -d -e K0S_TOKEN k0s       join a k0s cluster as a worker

USAGE
  sortie run [OPTIONS] PROFILE [ARGS...]
                                       start a machine, run a profile, attach (see run --help)
  sortie attach [ID]                   reattach to the run (detach: Ctrl-b d)
  sortie logs [ID]                     follow the run log
  sortie ssh [ID] [COMMAND...]         shell, or one command, on the machine
  sortie exec [ID] [--] COMMAND...     run one command on the machine, exit with its status
  sortie status [ID]                   machine state and whether the profile still runs
  sortie wait [--interval DUR] [ID]    block until the profile exits; exit with its status
  sortie pull [ID]                     fetch a gauntlet run's commits and uncommitted work (sortie-ID/wip)
  sortie ls|list                       list sessions, machine state and installed versions
  sortie rm [--force] [ID | AGENT | --all]
                                       stop the run, release the machine, delete its deploy key
  sortie prune                         forget archived or cancelled Grok sessions, delete their deploy keys
  sortie doctor [--backend=NAME] [--host=HOST] [--provider=NAME] [--profile=NAME]
                                       check local prerequisites for a backend and profile
  sortie update [--check]              replace this binary with the latest checksum-verified release
  sortie version|--version|-version    print the version
  sortie schema [COMMAND]              print the capability document (clispec.dev, JSON)
  sortie help [COMMAND]                show help for the whole CLI or one command

ID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one.

GLOBAL FLAGS (before the command)
  -o, --output=FMT     auto, text or json (default auto, which is text); json prints one JSON
                       document on stdout and reports an error as a JSON line on stderr

ENVIRONMENT
  SORTIE_BACKEND       default backend (grok, agy, provider or ssh, case-insensitive; default grok)
  SORTIE_PROVIDER      default external provider name for --backend=provider (runs sortie-provider-<NAME>)
  SORTIE_SSH_KEY       SSH private key (default ~/.ssh/id_ed25519); cloud backends need it
                       unencrypted (its public half is derived from it); ssh and provider also
                       accept an ssh-agent key (SSH_AUTH_SOCK)
  SSH_AUTH_SOCK        ssh-agent socket for the ssh and provider backends; ignored for cloud
                       backends (a relative value is an error: absolute path only)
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

// runUsage is run's help; its verbs are the backend names, the default backend and the profile names.
const runUsage = `Usage: sortie run [OPTIONS] PROFILE [ARGS...]

Start a machine, run PROFILE on it, and attach. OPTIONS go before PROFILE; ARGS after it go to the
profile verbatim: gauntlet's flags, or a script profile's own arguments.

  PROFILE              %[3]s;
                       shell opens a shell, the rest run a script. Or a path containing / to
                       your own script (needs a #! line), like cloud-init user data

  --backend=NAME       %[1]s (default: $SORTIE_BACKEND, else %[2]s)
  --host=[USER@]HOST[:PORT]
                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts
  --provider=NAME      external provider for the provider backend (default: $SORTIE_PROVIDER);
                       runs sortie-provider-<NAME> on PATH
  --provider-opt=K=V   provider option passed to provision (repeatable, provider backend only)
  --env-file=PATH      NAME=VALUE lines exported to gauntlet or a script profile; uploaded over SSH
                       (mode 600), so join tokens never reach the agent prompt or argv;
                       required keys are checked before the machine starts (k0s: K0S_TOKEN,
                       nomad: NOMAD_SERVERS; ghrunner: GH_RUNNER_URL and GH_RUNNER_TOKEN;
                       bench and geekbench: GEEKBENCH_LICENSE_EMAIL and
                       GEEKBENCH_KEY, or neither)
  -e, --env=NAME       add NAME with its value from sortie's environment to the env file
                       (repeatable; wins over an --env-file line); NAME=VALUE is refused, so
                       no value is on sortie's argv
  --image=REF          run the script profile in this container image (docker on the machine,
                       privileged, host network)
  -d, --detach         start the run but do not attach
  --keep               keep a cloud VM alive after the profile exits
  --message=TEXT       extra instructions for a cloud agent, carried out after it installs the
                       repository's dependencies and before the profile starts (no secrets: the
                       provider receives it in the agent's prompt)
  --rendezvous=NAME    how a cloud VM reports its address: ntfy (default),
                       gitref (a hidden ref in the private repo) or tailnet (the VM joins your
                       tailnet with its TS_AUTHKEY secret); see docs/rendezvous
  -h, --help           show this help
`

// listUsageBody is ls's help after its usage line, shared with its alias list.
const listUsageBody = "\n\nList sessions: machine state (running, finished, stopped, refused, failed, unknown), deploy key, and versions: the sortie that launched it, and the gauntlet and microagent installed on it, read from each running machine (the last ones read for a stopped one; n/a where none was recorded, as for profiles without gauntlet).\n"

// cmdUsage is per-command help for commands without a flag.FlagSet: a "Usage: ..." line plus a
// short note, printed by every help path (CMD --help, CMD -h, help CMD) instead of the global
// text. wait, rm and update use their FlagSet usage instead, so flag defaults cannot drift; run and
// doctor parse flags by hand, so their entries list them.
var cmdUsage = map[string]string{
	"run":     runUsage,
	"attach":  "Usage: sortie attach [ID]\n\nID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one. Needs a terminal; detach with Ctrl-b d.\n",
	"logs":    "Usage: sortie logs [ID]\n\nFollow the run log. ID defaults as for attach.\n",
	"status":  "Usage: sortie status [ID]\n\nMachine state and whether the profile still runs. ID defaults as for attach.\n",
	"pull":    "Usage: sortie pull [ID]\n\nFetch a gauntlet run's commits and uncommitted work (sortie-ID/wip). ID defaults as for attach.\n",
	"ssh":     "Usage: sortie ssh [ID] [COMMAND...]\n\nShell, or one command, on the machine (in the checkout for the gauntlet profile). The first argument is a session ID when one with that name exists. A shell needs a terminal; COMMAND exits with the remote command's status.\n",
	"ls":      "Usage: sortie ls" + listUsageBody,
	"exec":    "Usage: sortie exec [ID] [--] COMMAND...\n\nRun one command on the machine (in the checkout for the gauntlet profile) and exit with its status, like docker exec. Same as sortie ssh with a COMMAND; a missing COMMAND is a usage error, never a shell.\n",
	"list":    "Usage: sortie list" + listUsageBody,
	"prune":   "Usage: sortie prune\n\nForget archived or cancelled Grok sessions and delete their deploy keys. Saved logs are preserved.\n",
	"doctor":  "Usage: sortie doctor [flags]\n\n  --backend=NAME       %s (default: $SORTIE_BACKEND, else %s)\n  --host=[USER@]HOST[:PORT]\n                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts\n  --provider=NAME      external provider for the provider backend (default: $SORTIE_PROVIDER)\n  --profile=NAME       profile to check for: %s (default gauntlet)\n  -h, --help           show this help\n\nCheck local prerequisites for a backend and profile without starting anything.\n",
	"version": "Usage: sortie version|--version|-version\n\nPrint the version.\n",
	"schema":  "Usage: sortie schema [COMMAND]\n\nPrint the capability document (https://clispec.dev, version " + clispecVersion + ") as JSON: commands, arguments, output fields, error kinds and exit codes. With COMMAND, only that command's entry. Needs no network, credentials, or session store.\n",
}

// cmdHelp prints the global header plus cmdUsage[cmd]. run's and doctor's entries carry format
// verbs (backend names, default, profiles).
func (a *App) cmdHelp(cmd string) {
	text, ok := cmdUsage[cmd]
	if !ok {
		a.help()
		return
	}
	fmt.Fprint(a.Out, usageHeader)
	switch cmd {
	case "run", "doctor":
		fmt.Fprintf(a.Out, text, strings.Join(backend.Names(), ", "), defaultBackend, strings.Join(launchProfiles(), ", "))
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

func usageErrf(format string, args ...any) error { return usageError{fmt.Sprintf(format, args...)} }

// errUpRemoved answers the removed up command, which run replaced.
var errUpRemoved = usageError{"up was replaced by run: sortie run [OPTIONS] PROFILE [ARGS...], e.g. sortie run gauntlet review -r project (see sortie run --help)"}

// App holds what every command shares.
type App struct {
	Version string
	Out     io.Writer
	Err     io.Writer
	// json is set by -o json: data commands print JSON and Main reports errors as a JSON envelope.
	json bool
	// writeMu serializes concurrent Out/Err writes through errWriter, including
	// injected bytes.Buffer sinks in tests/simulators. Production Out (OnceWriter)
	// has its own mutex; os.Stderr writes atomically per Write on regular files/pipes.
	// SSH RunCtx copies stdout/stderr in separate goroutines to a.Err during setup
	// and rollback. resumeWhile writes Err while Interactive/vm.Attach use the terminal.
	// step/reconnecting/Log also lock: soleLaunch (Provision via Env.BootTailcat)
	// and backend Env.Log may write during a step, and reconnect notices overlap
	// resumeWhile's loop. Single-goroutine Fprintf(a.Out/a.Err) needs no lock.
	writeMu sync.Mutex
	Store   session.Store
	// storeFromEnv marks Store as session.DefaultStore() (production
	// Main): only then does a relative XDG_STATE_HOME fail commands; an
	// injected Store (tests, simulators) is the chosen location.
	storeFromEnv bool
	// realOut marks Out as the process stdout (production Main wraps it
	// in a OnceWriter, so comparing Out to os.Stdout fails): the launch
	// terminal check keys on it. Injected writers leave it false and skip
	// the check.
	realOut bool
	// Now is the wall clock for session timestamps and ages; nil uses time.Now.
	// A simulator fixes it so every persisted instant derives from one instant;
	// monotonic timers (retry, poll, keepalive) use real time unless their own
	// seam is set, so this alone does not replay a run.
	Now func() time.Time
	// TopicReader supplies ntfy-topic entropy; nil uses crypto/rand (via
	// backend.Env). A simulator passes a seeded reader so the topic (and the
	// cloud prompt's topic URL) reproduces; never seeded in production.
	TopicReader io.Reader
	// Sleep waits between `wait` polls; nil uses a real timer; ctx
	// cancellation wins either way. A simulator sets it to advance virtual
	// time. Via the wiring in dispatch/prepare/rm/update it also drives every
	// retry.Do backoff: GitHub API and release downloads
	// (github.Client.WithSleep), SSH dial (vm.DialSleep) and the grok Connect
	// RPC (backend.SetRPCSleep), so a seeded run's whole attempt sequence
	// replays on virtual time.
	Sleep func(ctx context.Context, d time.Duration) error
}

// syncWriter serializes concurrent writes to a shared sink: ssh copies
// stdout/stderr from separate goroutines, so one raw writer for both races.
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
// and streamCmd's SSH copy (via errWriter, the same lock) can write a.Err
// concurrently; the lock keeps a non-goroutine-safe sink (bytes.Buffer)
// intact.
func (a *App) writeErrLocked(s string) {
	// A nil sink (an App built without Err, which errWriter already
	// tolerates) is discarded: fmt.Fprint on a nil writer panics, and
	// resumeAgent writes from its own goroutine, where that panic ends the
	// process.
	if a.Err == nil {
		return
	}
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
		// Data that never reached stdout (closed fd, full disk) is not
		// success: help, version, ls etc. ignore their Fprint errors, so the
		// recorder is the only witness. A failed command keeps its own
		// code/message below.
		if werr != nil {
			return a.report(kindIO, 1, "write stdout: "+textbound.RedactFSErr(werr).Error())
		}
		// status/ls render cancelled probes as "unknown" and return nil;
		// Ctrl-C/SIGTERM still exits 130, never 0.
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
	// Mirror the injected clock and sleep into the package-level seams
	// (dial, grok RPC, lock) whose call sites carry no App/Env, so a
	// simulated run steps every retry backoff on virtual time (the GitHub
	// client gets WithSleep per construction). Nil in production keeps the
	// real timers.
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
	if cmd == "up" {
		return errUpRemoved
	}
	// -o/--output is documented before the command (schema global_args): after it,
	// name the global flag instead of calling it unknown. A command token that is
	// no command at all (a leading "--") stays an unknown command.
	if cmd != "" && !isFlagArg(cmd) {
		if tok, ok := misplacedGlobalOutput(cmd, rest); ok {
			return usageErrf("%s is a global flag; put it before the command (sortie -o json %s)", tok, cmd)
		}
	}
	// A relative XDG_STATE_HOME names no state dir: fail every
	// store-backed command at startup (like cacheDir's relative rule)
	// rather than silently use the home fallback store. Help/version/update
	// need no store (update's cache dir fails on its own); doctor must run
	// to report this. run is checked in App.run after parseRunFlags, so a
	// usage error (exit 2) or --help wins.
	if a.storeFromEnv && storeBackedCmd(cmd) && !anyHelpArg(rest) {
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
		if isHelpArg(rest) {
			a.cmdHelp("ssh")
			return nil
		}
		return a.ssh(ctx, rest)
	case "exec":
		if isHelpArg(rest) {
			a.cmdHelp("exec")
			return nil
		}
		return a.exec(ctx, rest)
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
			if rest[0] == "up" {
				return errUpRemoved
			}
			if _, ok := cmdUsage[rest[0]]; ok {
				a.cmdHelp(rest[0])
				return nil
			}
			switch rest[0] {
			case "wait", "rm", "update":
				// FlagSet owners: `help CMD` is exactly `CMD --help`.
				return a.dispatch(ctx, []string{rest[0], "--help"})
			default:
				return unknownCommandErr(rest[0])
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
	case "run":
		return a.run(ctx, rest)
	case "":
		a.help()
		return nil
	}
	if name, _, _ := strings.Cut(cmd, "="); isHelpToken(cmd) || name == "--version" || name == "-version" {
		return usageErrf("%s takes no value (see sortie --help)", name) // the bare spellings are dispatched above
	}
	return unknownCommandErr(cmd)
}

// setUsage gives fs a Usage printing the usage line, flag defaults and an
// optional note. parseFlagsErr captures and replays it (with the global
// header for help, not for errors).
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

// printFlagDefaults lists fs's flags in the layout of run's and doctor's help: --name=VALUE, the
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

// isHelpArg reports whether the first argument is a help token
// (isHelpToken), so `CMD -help` helps on every command instead of
// falling through to a launch.
func isHelpArg(args []string) bool {
	return len(args) > 0 && isHelpToken(args[0])
}

// storeBackedCmd reports whether cmd needs the session store (and thus
// the dispatch-time XDG_STATE_HOME gate). Help spellings as cmd are not
// listed: dispatch handles them without the store.
func storeBackedCmd(cmd string) bool {
	switch cmd {
	case "attach", "logs", "status", "pull", "ssh", "exec", "wait", "ls", "list", "rm", "prune":
		return true
	}
	return false
}

// isHelpToken reports whether arg is a spelling the FlagSet commands
// (wait, rm, update) treat as flag.ErrHelp: -h, --h, -help or --help,
// each with an optional "=value" the flag package discards. Hand-parsed
// commands accept the same set, so `CMD --help=x` and `CMD --h` show help
// (stdout, exit 0) on every command. "--helpfoo" and "-he" are ordinary
// flag arguments.
func isHelpToken(arg string) bool {
	name, _, _ := strings.Cut(arg, "=")
	return name == "-h" || name == "--h" || name == "-help" || name == "--help"
}

// anyHelpArg reports whether any argument before a "--" terminator is a
// help token. The FlagSet commands (wait, rm, update) honor help anywhere
// flags may appear; doctor matches, so `doctor --backend=ssh --help`
// shows help, not a "doctor takes only ..." error. Commands with operands
// (status ID, ssh COMMAND) check only the first argument, so a later -h
// stays data.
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

// isFlagArg reports whether arg is "-" plus at least one character. A bare
// "-" is an ordinary argument. "--" also matches; callers strip it
// (stripDoubleDash) first.
func isFlagArg(arg string) bool { return len(arg) > 1 && arg[0] == '-' }

// hasDoubleDash reports whether args opens with the "--" terminator, after
// which no argument is a flag.
func hasDoubleDash(args []string) bool { return len(args) > 0 && args[0] == "--" }

// stripDoubleDash drops a leading "--" terminator, as flag.FlagSet does
// for wait, rm and update.
func stripDoubleDash(args []string) []string {
	if hasDoubleDash(args) {
		return args[1:]
	}
	return args
}

// parseFlagsErr parses fs with output captured so help prints once to stdout
// (help=true, exit 0) and a parse error once to stderr as a usage error (exit 2).
// The flag package already wrote the error and usage into buf, so the returned
// usageError has empty text and Main prints nothing more in text mode. Under -o
// json stderr carries only the error envelope, whose message is the flag
// package's error line: a script parsing it gets one JSON object, not prose.
func (a *App) parseFlagsErr(fs *flag.FlagSet, args []string) (bool, error) {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(a.Out, usageHeader)
			fmt.Fprint(a.Out, buf.String())
			return true, nil
		}
		if a.json {
			return false, usageErrf("%s", err.Error())
		}
		// "sortie: " prefixes the error line only; usage lines stay bare.
		fmt.Fprintf(a.Err, "sortie: %s", textbound.RedactHome(buf.String()))
		return false, usageError{""}
	}
	return false, nil
}

// launchProfiles are the names run's PROFILE and doctor's --profile take: every profile but custom,
// which a script path selects.
func launchProfiles() []string {
	return slices.DeleteFunc(remote.Profiles(), func(p string) bool { return p == remote.ProfileCustom })
}

func (a *App) help() {
	fmt.Fprint(a.Out, usage)
}

// withSession resolves the one optional ID argument a command takes; dispatch
// refuses a second one.
func (a *App) withSession(ctx context.Context, args []string, fn func(*session.Session) error) error {
	id := first(args)
	if id != "" && !session.ValidID(id) {
		return usageErrf("invalid session id")
	}
	s, err := a.resolve(ctx, id)
	if err != nil {
		return err
	}
	return fn(s)
}

// resolveCtxTop is resolve's repo-top lookup; a var so a test can prove
// the explicit-id path never calls (or hangs on) it.
var resolveCtxTop = gitrepo.TopCtx

func (a *App) resolve(ctx context.Context, id string) (*session.Session, error) {
	// An explicit id skips the git lookup, so a broken/hung git (or a
	// cancelled ctx) cannot block a command that named its session.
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

// runFlags are run's options, PROFILE and the arguments after it.
type runFlags struct {
	backend, host      string
	provider           string              // external provider name for --backend=provider
	providerOpts       map[string][]string // parsed --provider-opt KEY=VALUE pairs
	message            string              // extra instructions for a cloud agent's prompt
	rendezvous         string              // backend.RendezvousGitRef, or "" for ntfy
	detach, keep, help bool
	profile            string   // session.Profile: "" is gauntlet
	profileFile        string   // local script for the custom profile
	envFile            string   // local KEY=VALUE file uploaded for gauntlet or a script profile
	env                []string // -e names, each set, non-empty and single-line in sortie's environment
	image              string   // container image a script profile runs in
	gauntlet           []string // arguments for the profile: gauntlet flags, or a script profile's args
}

// runShortFlags are run's docker-style one-letter spellings of its long flags.
var runShortFlags = map[string]string{"-d": "detach", "-e": "env"}

// parseRunFlags parses run's OPTIONS PROFILE [ARGS...]. Options are --NAME, --NAME=VALUE (or --NAME
// VALUE for valued flags), -d, -e NAME (or -e=NAME) and help tokens, in any order; a "--" ends them.
// The next argument is PROFILE: a launch profile, or the operator's own script when it contains a
// path separator. Everything after PROFILE goes to the profile untouched, flags included. The
// backend name (env or flag) is trimmed and case-folded, so "SSH" and "ssh" are one backend and the
// session records the canonical spelling.
func parseRunFlags(args []string) (runFlags, error) {
	f := runFlags{backend: foldBackendName(textbound.TrimEnvToken(os.Getenv("SORTIE_BACKEND")))}
	if f.backend == "" {
		f.backend = defaultBackend
	}
	var rawProviderOpts []string
	profile, haveProfile := "", false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || !isFlagArg(arg) {
			if arg == "--" {
				i++
			}
			if i < len(args) {
				profile, haveProfile = args[i], true
				f.gauntlet = append(f.gauntlet, args[i+1:]...)
			}
			break
		}
		if isHelpToken(arg) {
			f.help = true
			continue
		}
		if long, ok := runShortFlags[arg[:2]]; ok && (len(arg) == 2 || arg[2] == '=') {
			arg = "--" + long + arg[2:]
		}
		name, ok := strings.CutPrefix(arg, "--")
		if !ok {
			// The argument is not echoed: it may be free-form text meant for the profile.
			return f, usageErrf("unknown flag; options go before PROFILE (see sortie run --help)")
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
			// Paths get the ASCII-only trim path envs get: an NBSP or BOM at
			// either end is part of the file name. Other values are tokens or
			// text, where Unicode-space padding and a BOM (editor/Windows
			// clipboard) trim like ASCII space.
			if name == "env-file" {
				v = strings.Trim(v, " \t\r\n")
			} else {
				v = textbound.TrimEnvToken(v)
			}
			if v == "" {
				return "", usageErrf("--%s needs a value", name)
			}
			if name == "backend" || name == "provider" {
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
		case "provider":
			f.provider, err = value()
		case "provider-opt":
			var pair string
			if pair, err = value(); err == nil {
				rawProviderOpts = append(rawProviderOpts, pair)
			}
		case "message":
			if f.message, err = value(); err == nil {
				if verr := backend.ValidateMessage(f.message); verr != nil {
					err = usageErrf("--message: %v", verr)
				}
			}
		case "rendezvous":
			var v string
			if v, err = value(); err == nil {
				switch v {
				case backend.RendezvousNtfy:
					f.rendezvous = ""
				case backend.RendezvousGitRef, backend.RendezvousTailnet:
					f.rendezvous = v
				default:
					err = usageErrf("--rendezvous: %q is not ntfy, gitref or tailnet", v)
				}
			}
		case "detach":
			err = boolean(&f.detach)
		case "env-file":
			f.envFile, err = value()
		case "env":
			var key string
			if key, err = value(); err == nil {
				err = checkEnvKey(key)
				f.env = append(f.env, key)
			}
		case "image":
			if f.image, err = value(); err == nil && !session.ValidImage(f.image) {
				err = usageErrf("--image: not a container image reference")
			}
		case "keep":
			err = boolean(&f.keep)
		default:
			err = usageErrf("unknown flag; options go before PROFILE (see sortie run --help)") // not echoed: the name may be free-form text
		}
		if err != nil {
			return f, err
		}
	}
	if f.help {
		return f, nil // help wins over the cross-checks below: nothing runs
	}
	switch {
	case !haveProfile:
		return f, usageErrf("run needs a PROFILE: %s, or a path to your own script (see sortie run --help)", strings.Join(launchProfiles(), ", "))
	case strings.ContainsAny(profile, "/"+string(os.PathSeparator)):
		f.profile, f.profileFile = remote.ProfileCustom, profile
	case profile == remote.ProfileGauntlet:
	case profile == remote.ProfileCustom || !remote.KnownProfile(profile):
		// Not echoed, as for flags: the token may be free-form text.
		return f, usageErrf("unknown profile; use one of %s, or a path to your own script (containing /)", strings.Join(launchProfiles(), ", "))
	default:
		f.profile = profile
	}
	script := f.profile != "" && f.profile != remote.ProfileShell
	if f.profile == remote.ProfileShell && len(f.gauntlet) != 0 {
		return f, usageErrf("the shell profile takes no arguments")
	}
	if !script && f.image != "" {
		return f, usageErrf("--image is for script profiles, not gauntlet or shell")
	}
	if f.profile == remote.ProfileShell && (f.envFile != "" || len(f.env) != 0) {
		return f, usageErrf("--env-file and -e are for gauntlet and script profiles, not shell")
	}
	if f.host != "" && f.backend != "ssh" {
		return f, usageErrf("--host is for the ssh backend only")
	}
	if f.provider != "" && f.backend != "provider" {
		return f, usageErrf("--provider is for the provider backend only")
	}
	if len(rawProviderOpts) > 0 && f.backend != "provider" {
		return f, usageErrf("--provider-opt is for the provider backend only")
	}
	if len(rawProviderOpts) > 0 {
		var perr error
		if f.providerOpts, perr = backend.ParseProviderOpts(rawProviderOpts); perr != nil {
			return f, usageErrf("%s", perr.Error())
		}
	}
	if f.backend == "provider" && f.provider == "" {
		f.provider = foldBackendName(textbound.TrimEnvToken(os.Getenv("SORTIE_PROVIDER")))
	}
	if f.message != "" && (f.backend == "ssh" || f.backend == "provider") {
		return f, usageErrf("--message is for cloud backends; the %s backend has no agent to read it", f.backend)
	}
	if f.rendezvous != "" && (f.backend == "ssh" || f.backend == "provider") {
		return f, usageErrf("--rendezvous is for cloud backends; the %s backend reports its address directly", f.backend)
	}
	return f, nil
}

// foldBackendName canonicalizes a backend name (env or flag) for the closed
// ASCII set backend registers: NFC + full case folding. strings.ToLower
// alone misses fold-equal spellings: cases.Fold maps long-s to s, sharp-s
// to ss, Kelvin sign to k; NFC collapses NFD spellings. No NFKC: fullwidth
// forms are a different token, not a case variant, and stay unknown.
func foldBackendName(s string) string {
	// ASCII fast path, identical to the general path (NFC is identity and
	// Fold is lower-casing on ASCII): skips Fold's per-call caser
	// allocation for the usual ASCII names.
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

func (f runFlags) options() map[string]string {
	opts := map[string]string{
		"host":     f.host,
		"provider": f.provider,
	}
	if enc, err := backend.EncodeProviderOpts(f.providerOpts); err == nil && enc != "" {
		opts["provider_opts"] = enc
	}
	return opts
}

// backendFor rebuilds a session's backend from what the session recorded.
func backendFor(s *session.Session) (backend.Backend, error) {
	opts := map[string]string{}
	if s.Provider != "" {
		opts["provider"] = s.Provider
	}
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

// qSessionDir is sessionDirPath quoted for the remote login shell: IDs come from session state
// and never reach a remote command unquoted. vm.UploadCtx paths stay raw: it quotes them.
func qSessionDir(s *session.Session) string { return remote.Path(sessionDirPath(s)) }

// tmuxTarget names the run's tmux session exactly (=), quoted because zsh expands a leading = and the
// remote login shell may be zsh.
func tmuxTarget(s *session.Session) string { return remote.Quote("=sortie-" + s.ID) }

// cacheDir holds verified release downloads. XDG_CACHE_HOME is a path
// env (ASCII trim only, like XDG_STATE_HOME/SORTIE_SSH_KEY: a leading
// Unicode space is a real path character) handled here, not by
// os.UserCacheDir: blank counts as unset (as in DefaultStore), while
// UserCacheDir errors on a padded or blank value as relative.
func cacheDir() (string, error) {
	if d := strings.Trim(os.Getenv("XDG_CACHE_HOME"), " \t\r\n"); d != "" {
		if !filepath.IsAbs(d) {
			return "", fmt.Errorf("path in $XDG_CACHE_HOME is relative")
		}
		return filepath.Join(d, "sortie"), nil
	}
	if _, set := os.LookupEnv("XDG_CACHE_HOME"); set {
		// Blank: os.UserCacheDir would call it relative, so use the
		// platform default. textbound.HomeDir rejects an empty home, which
		// would yield a cwd-relative ".cache/sortie".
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
	// args carry operator/network text (tags, workdirs): an embedded
	// newline/escape must not forge a log line or repaint the terminal.
	a.writeErrLocked(fmt.Sprintf("%s\n", "==> "+textbound.SingleLine(textbound.RedactHome(fmt.Sprintf(format, args...)))))
}
