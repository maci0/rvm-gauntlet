// Package cli implements the rvm-gauntlet commands.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/maci0/rvm-gauntlet/internal/backend"
	"github.com/maci0/rvm-gauntlet/internal/gitrepo"
	"github.com/maci0/rvm-gauntlet/internal/remote"
	"github.com/maci0/rvm-gauntlet/internal/session"
)

// defaultBackend is used when neither --rvm-backend nor RVM_BACKEND names one.
const defaultBackend = "grok"

const usage = `rvm-gauntlet: run gauntlet for this git repo on a remote machine, attached like a local run

USAGE
  rvm-gauntlet [rvm flags] [gauntlet flags...]   start a machine, run gauntlet there, attach
  rvm-gauntlet attach [ID]                       reattach to the run (detach: Ctrl-b d)
  rvm-gauntlet logs [ID]                         follow the gauntlet log
  rvm-gauntlet ssh [ID] [COMMAND...]             shell, or one command, in the checkout
  rvm-gauntlet status [ID]                       machine state and whether gauntlet still runs
  rvm-gauntlet wait [--interval DUR] [ID]        block until gauntlet exits; exit with its status
  rvm-gauntlet pull [ID]                         fetch the run's commits and uncommitted work (rvm-ID/wip)
  rvm-gauntlet ls                                list sessions and their machine state
  rvm-gauntlet rm [--force] [ID | --all]         stop the run, release the machine, delete its deploy key
  rvm-gauntlet doctor [rvm flags]                check local prerequisites for a backend
  rvm-gauntlet update [--check]                  replace this binary with the latest verified release
  rvm-gauntlet version                           print the version

RVM FLAGS (all other flags, and everything after --, go to gauntlet unchanged)
  --rvm-backend=NAME   %s (default: $RVM_BACKEND, else %s)
  --rvm-host=[USER@]HOST[:PORT]
                       server for the ssh backend; its host key must be in ~/.ssh/known_hosts
  --rvm-detach         start the run but do not attach
  --rvm-keep           keep a cloud VM alive after gauntlet exits
  --rvm-help           show this help

ID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one.

ENVIRONMENT
  RVM_BACKEND          default backend (grok, agy or ssh; default grok)
  RVM_SSH_KEY          SSH private key (default ~/.ssh/id_ed25519); ssh-agent keys are offered too
  MICROAGENT_CONFIG    microagent config to copy to the machine (default ~/.microagent/config.toml)
  GH_TOKEN, GITHUB_TOKEN
                       GitHub token, else the gh CLI's
  XDG_STATE_HOME       sessions live in $XDG_STATE_HOME/rvm-gauntlet (default
                       ~/.local/state/rvm-gauntlet; a relative value is ignored)
  XDG_CACHE_HOME       release downloads cache (default ~/.cache/rvm-gauntlet, via
                       os.UserCacheDir)
`

// exitCode is an error that carries a process exit status and prints nothing.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// App holds what every command shares.
type App struct {
	Version string
	Out     io.Writer
	Err     io.Writer
	Store   session.Store
}

// Main runs one command line and returns the process exit status.
func Main(version string, args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := &App{Version: version, Out: os.Stdout, Err: os.Stderr, Store: session.DefaultStore()}
	err := a.dispatch(ctx, args)
	var code exitCode
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(a.Err, "rvm-gauntlet: interrupted")
		return 130
	}
	fmt.Fprintln(a.Err, "rvm-gauntlet:", err)
	return 1
}

func (a *App) dispatch(ctx context.Context, args []string) error {
	cmd, rest := "", args
	if len(args) > 0 {
		cmd, rest = args[0], args[1:]
	}
	switch cmd {
	case "attach":
		return a.withSession(rest, func(s *session.Session) error { return a.attach(ctx, s) })
	case "logs":
		return a.withSession(rest, func(s *session.Session) error { return a.logs(ctx, s) })
	case "ssh":
		return a.ssh(ctx, rest)
	case "status":
		return a.withSession(rest, func(s *session.Session) error { return a.status(ctx, s) })
	case "wait":
		return a.wait(ctx, rest)
	case "pull":
		return a.withSession(rest, func(s *session.Session) error { return a.pull(ctx, s) })
	case "ls", "list":
		return a.list(ctx)
	case "rm":
		return a.remove(ctx, rest)
	case "doctor":
		return a.doctor(ctx, rest)
	case "update", "upgrade":
		return a.update(ctx, rest)
	case "version", "--version":
		fmt.Fprintln(a.Out, "rvm-gauntlet", a.Version)
		return nil
	case "help", "-h", "--help":
		a.help()
		return nil
	}
	return a.run(ctx, args)
}

func (a *App) help() {
	fmt.Fprintf(a.Out, usage, strings.Join(backend.Names(), ", "), defaultBackend)
}

// withSession resolves the one optional ID argument a command takes.
func (a *App) withSession(args []string, fn func(*session.Session) error) error {
	if len(args) > 1 {
		return fmt.Errorf("expected at most one session ID, got %q", args)
	}
	s, err := a.resolve(first(args))
	if err != nil {
		return err
	}
	return fn(s)
}

func (a *App) resolve(id string) (*session.Session, error) {
	top, _ := gitrepo.Top() // outside a repo, fall back to the newest session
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
	detach, keep, help bool
	gauntlet           []string
}

// parseRunFlags takes --rvm-NAME and --rvm-NAME=VALUE (or --rvm-NAME VALUE for valued flags) anywhere
// on the line, up to a "--" after which everything is gauntlet's. An unknown --rvm- flag is an error,
// never forwarded.
func parseRunFlags(args []string) (runFlags, error) {
	f := runFlags{backend: strings.TrimSpace(os.Getenv("RVM_BACKEND"))}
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
					return "", fmt.Errorf("--rvm-%s needs a value", name)
				}
				i++
				v = args[i]
			}
			v = strings.TrimSpace(v)
			if v == "" {
				return "", fmt.Errorf("--rvm-%s needs a value", name)
			}
			return v, nil
		}
		boolean := func(dst *bool) error {
			if hasVal {
				return fmt.Errorf("--rvm-%s takes no value", name)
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
		case "detach":
			err = boolean(&f.detach)
		case "keep":
			err = boolean(&f.keep)
		case "help":
			err = boolean(&f.help)
		default:
			err = fmt.Errorf("unknown flag --rvm-%s (see rvm-gauntlet --rvm-help)", name)
		}
		if err != nil {
			return f, err
		}
	}
	if f.host != "" && f.backend != "ssh" {
		return f, fmt.Errorf("--rvm-host is for the ssh backend, not %s", f.backend)
	}
	return f, nil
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

// sessionDir is the session's directory on the machine, as a ~/ path safe to use unquoted: IDs are
// digits and a dash.
func sessionDir(s *session.Session) string {
	return strings.ReplaceAll(backend.SessionDir, "{id}", s.ID)
}

// tmuxTarget names the run's tmux session exactly (=), quoted because zsh expands a leading = and the
// remote login shell may be zsh.
func tmuxTarget(s *session.Session) string { return remote.Quote("=rvm-" + s.ID) }

// cacheDir holds verified release downloads.
func cacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "rvm-gauntlet"), nil
}

func (a *App) step(format string, args ...any) {
	fmt.Fprintf(a.Err, "==> "+format+"\n", args...)
}
