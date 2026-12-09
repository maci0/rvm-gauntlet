package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/gitrepo"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

// maxPubKeyBytes caps the sibling .pub read in doctor: a public key is one
// short line, so anything past this is not a key doctor should buffer
// whole. The read error is ignored by the caller (a missing/unreadable
// sibling only loses the mismatch warning), so an oversized sibling reads
// as absent rather than failing doctor.
const maxPubKeyBytes = 16 << 10

// grokSortieAgents lists the live Grok agents sortie launched; tests swap it for a fixed list.
var grokSortieAgents = backend.GrokSortieAgents

// check is one doctor line: a failed check makes doctor exit 1, a warning does not.
type check struct {
	name string
	err  error
	warn bool
}

// grokAgentChecks names each live Grok agent sortie launched that no session tracks: it can hold a
// VM, and only rm --force AGENT archives it.
func (a *App) grokAgentChecks(ctx context.Context) []check {
	const name = "Grok agents sortie launched"
	agents, err := grokSortieAgents(ctx)
	if err != nil {
		return []check{{name: name, err: err, warn: true}}
	}
	sessions, err := a.Store.List()
	if err != nil {
		return []check{{name: name, err: err, warn: true}}
	}
	tracked := map[string]bool{}
	for _, s := range sessions {
		if s.Backend == "grok" && s.Agent != "" {
			tracked[s.Agent] = true
		}
	}
	var untracked []check
	for _, ag := range agents {
		if tracked[ag.ID] {
			continue
		}
		state := string(ag.Status)
		if ag.Paused {
			state = "paused"
		}
		untracked = append(untracked, check{
			name: fmt.Sprintf("Grok agent %s (%s) %q", ag.ID, state, ag.Name),
			err:  fmt.Errorf("no session tracks it; sortie rm --force %s archives it", ag.ID), warn: true})
	}
	if len(untracked) == 0 {
		return []check{{name: name + ": every live one has a session"}}
	}
	return untracked
}

// doctor reports whether a run with these flags could start, without starting anything.
func (a *App) doctor(ctx context.Context, args []string) error {
	// Help anywhere before "--" (e.g. after --backend=ssh) shows help,
	// like the FlagSet commands; doctor takes no operands after which a
	// -h could be data.
	if anyHelpArg(args) {
		a.cmdHelp("doctor")
		return nil
	}
	// Only the flags that select a backend: the launch flags change a run, not its preconditions,
	// so accepting them would claim a check that cannot reflect them. The error names no value:
	// doctor output is meant to be pasted into bug reports.
	for i := 0; i < len(args); i++ {
		name, _, hasVal := strings.Cut(args[i], "=")
		if name != "--backend" && name != "--host" && name != "--profile" {
			return usageErrf("doctor takes only --backend, --host and --profile (see sortie doctor --help)")
		}
		if !hasVal {
			i++
		}
	}
	f, err := parseRunFlags(args)
	if err != nil {
		return err
	}
	// The same split prepare makes: only gauntlet needs the token, microagent
	// config and git identity; gauntlet and every grok launch need a clean repo.
	gauntlet := f.profile == ""
	needRepo := gauntlet || f.backend == "grok"
	home, herr := textbound.HomeDir()
	if herr != nil {
		home = os.TempDir() // checks below report FAIL at these paths instead of probing cwd-relative ones
	}
	onPath := func(bin string) error { _, err := exec.LookPath(bin); return err }
	exists := func(p string) error {
		_, err := os.Stat(p)
		if err != nil {
			return textbound.RedactFSErr(err)
		}
		return nil
	}
	// Built first so the SSH-key check can match the backend: a cloud VM accepts only
	// the key file (FileKeyPubAndErr), an ssh server also takes ssh-agent keys (HasUsableKey).
	// prepare enforces the same split, so the SSH-key check fails exactly when a launch would.
	b, berr := backend.New(f.backend, f.options())
	// Cloud needs the file key only: skip HasUsableKey's agent dial + file
	// read, which its result would discard anyway. One signer load
	// serves both the SSH-key check and the derived-public-key check
	// below (two separate loads would re-read and re-parse the key each).
	var keyErr error
	var derivedPub string
	var derivedErr error
	cloud := berr == nil && b.Cloud()
	if cloud {
		derivedPub, derivedErr = vm.FileKeyPubAndErr()
		keyErr = derivedErr
	} else {
		keyErr = vm.HasUsableKey()
	}
	// cacheDir is a launch/update precondition (a relative XDG_CACHE_HOME
	// is an error there): report it here too, so doctor passes only when a
	// launch could actually start. The resolved path is named on success
	// so the operator can see where downloads will land.
	cache, cacheErr := cacheDir()
	cacheName := "release cache dir"
	if cacheErr == nil {
		cacheName = "release cache dir " + textbound.DisplayPath(cache)
	}
	keyPath, microCfg := vm.KeyPath(), microagentConfig()
	// A relative SORTIE_SSH_KEY resolves against the cwd, so doctor (and a
	// launch) must name that instead of probing whatever the cwd holds:
	// fold it into both key checks so neither reads a cwd-relative key.
	if kerr := vm.KeyPathErr(); kerr != nil {
		keyErr = kerr
		derivedErr = kerr
		derivedPub = ""
	}
	// A relative SSH_AUTH_SOCK is dialed cwd-relative by auth(), the
	// same silent cwd dependence KeyPathErr refuses for SORTIE_SSH_KEY:
	// fold it into the key line for the ssh backend (cloud backends
	// ignore the agent socket entirely).
	if !cloud {
		if serr := vm.AgentSockErr(); serr != nil && keyErr == nil {
			keyErr = serr
		}
	}
	// A default microagent config with no home names no operator file:
	// report the cause instead of probing the temp-dir anchor (which a
	// planted file there would pass while a launch refuses).
	checks := []check{
		{name: "git on PATH", err: onPath("git")},
		{name: "SSH key " + textbound.DisplayPath(keyPath), err: keyErr},
	}
	if gauntlet {
		microErr := microagentConfigErr()
		if microErr == nil {
			microErr = checkMicroagentConfig(microCfg)
		}
		checks = append(checks, check{name: "microagent config " + textbound.DisplayPath(microCfg), err: microErr})
	}
	checks = append(checks, check{name: cacheName, err: cacheErr})
	// State dir mirrors the cache check: a relative XDG_STATE_HOME is
	// ignored by DefaultStore, so report it FAIL here (doctor stays
	// runnable; store-backed commands refuse at dispatch).
	if serr := session.StateDirErr(); serr != nil {
		checks = append(checks, check{name: "session state dir", err: serr})
	} else {
		checks = append(checks, check{name: "session state dir " + textbound.DisplayPath(a.Store.Dir)})
	}
	if gauntlet {
		_, terr := github.TokenCtx(ctx)
		checks = append(checks, check{name: "GitHub token", err: terr})
	}
	var rerr error
	if needRepo {
		_, rerr = gitrepo.CheckCtx(ctx)
		checks = append(checks, check{name: "current dir is a clean, pushed GitHub repo", err: rerr})
	}
	if gauntlet && rerr == nil {
		// One --get-regexp answers both rows (as prepare does) instead of
		// two git processes; a failed call fails both rows with that error.
		cfg, cerr := gitrepo.GitCtx(ctx, "config", "--get-regexp", "-z", `^user\.(name|email)$`)
		name, email := "", ""
		if cerr == nil {
			name, email = parseGitIdentity(cfg)
		}
		if cerr != nil {
			checks = append(checks, check{name: "git user.name", err: cerr}, check{name: "git user.email", err: cerr})
		} else {
			if name == "" {
				checks = append(checks, check{name: "git user.name", err: errors.New("git user.name is not set")})
			} else {
				checks = append(checks, check{name: "git user.name"})
			}
			if email == "" {
				checks = append(checks, check{name: "git user.email", err: errors.New("git user.email is not set")})
			} else {
				checks = append(checks, check{name: "git user.email"})
			}
		}
	}

	checks = append(checks, check{name: "backend", err: berr})
	if berr == nil && b.Cloud() {
		// Derive the public half from the private key, exactly as prepare
		// does: a missing/stale/mismatched sibling .pub is then a doctor
		// FAIL at the source (before the SSH-key check above consumes the
		// same error), never a VM that can never be dialled. Naming the
		// derived line's check after the private key matches what prepare
		// validates.
		var pubErr error
		var derived string
		if derivedErr != nil {
			pubErr = derivedErr
		} else if derived, pubErr = backend.ValidatePubKey(derivedPub, keyPath); pubErr != nil {
			// derived stays "" on failure; the sibling check below is skipped.
		}
		checks = append(checks, check{name: "public key (derived from " + textbound.DisplayPath(keyPath) + ")", err: pubErr})
		// A sibling .pub that exists but disagrees is worth a warning line:
		// prepare ignores it now, but other tools (ssh-agent, installers)
		// still read it, and a stale one misleads hand checks. Warn, never fail.
		if pubErr == nil {
			if b2, rerr := textbound.ReadCappedFile(keyPath+".pub", maxPubKeyBytes); rerr == nil {
				if sibling, serr := backend.ValidatePubKey(string(b2), keyPath); serr == nil && sibling != derived {
					checks = append(checks, check{name: "public key " + textbound.DisplayPath(keyPath+".pub") + " does not match the private key (ignored; regenerate it with ssh-keygen -y -f " + textbound.DisplayPath(keyPath) + " > " + textbound.DisplayPath(keyPath) + ".pub)", err: errors.New("ignored: the public half is derived from the private key"), warn: true})
				}
			}
		}
	}
	switch f.backend {
	case "grok":
		login := exists(filepath.Join(home, ".grok", "auth.json"))
		checks = append(checks, check{name: "grok login", err: login})
		if login == nil {
			checks = append(checks, a.grokAgentChecks(ctx)...)
		}
	case "agy":
		checks = append(checks,
			check{name: "agy on PATH", err: onPath("agy")},
			check{name: "tmux on PATH", err: onPath("tmux")},
			check{name: "agy settings", err: exists(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"))})
	case "ssh":
		if berr == nil {
			checks = append(checks, a.probeServer(ctx, b))
		}
	}

	type checkResult struct {
		Name    string  `json:"name"`
		Status  string  `json:"status"`
		Message *string `json:"message"`
	}
	results := make([]checkResult, len(checks))
	failed := false
	for i, c := range checks {
		status := "ok"
		switch {
		case c.err != nil && c.warn:
			status = "warn"
		case c.err != nil:
			status, failed = "fail", true
		}
		// One shareable line: c.err may wrap os errors carrying the raw
		// key/config paths, and terminal escapes must not survive into the
		// pasted output either.
		results[i] = checkResult{Name: textbound.SingleLine(textbound.RedactHome(c.name)), Status: status}
		if c.err != nil {
			results[i].Message = optional(textbound.SingleLine(textbound.RedactHome(c.err.Error())))
		}
	}
	if a.json {
		if err := a.emit(struct {
			Backend string        `json:"backend"`
			OK      bool          `json:"ok"`
			Checks  []checkResult `json:"checks"`
		}{f.backend, !failed, results}); err != nil {
			return err
		}
	} else {
		for _, r := range results {
			mark := map[string]string{"ok": "ok  ", "warn": "warn", "fail": "FAIL"}[r.Status]
			fmt.Fprintf(a.Out, "%s  %s", mark, r.Name)
			if r.Message != nil {
				fmt.Fprintf(a.Out, ": %s", *r.Message)
			}
			fmt.Fprintln(a.Out)
		}
	}
	// An interrupt during the checks (the token lookup, the git probe, or
	// the bounded server probe above) is not a failed check: report it as
	// interrupted (Main maps it to 130), like every other command, instead
	// of folding the cancelled probe into a FAIL line and exiting 1.
	if err := ctx.Err(); err != nil {
		return err
	}
	if failed {
		return withKind(kindCheckFailed, errors.New("a doctor check failed"))
	}
	return nil
}

// sha256Tool accepts either GNU sha256sum (Linux, coreutils) or BSD shasum -a 256
// (where coreutils is absent): the remote probe uses the capability, not the
// command name. The remote must still be Linux x86_64 (setup.sh refuses other
// hosts: gauntlet/microagent are linux_amd64), so a passing probe here does not
// make a macOS/arm64 ssh server runnable — it only means the hash tool exists.
const sha256Tool = `(command -v sha256sum >/dev/null || command -v shasum >/dev/null) || printf 'sha256sum/shasum '`

// probeServer connects to an ssh backend's server and checks the tools the remote scripts need
// (bash, git, tmux, curl and a SHA-256 tool; jq/xz are checked only when a Zig project needs them).
// Bounded by probeTimeout like every sibling probe (runState, ls, rm): without
// it a server that accepts TCP but never completes the SSH handshake (or a
// remote command that never returns) hangs doctor forever.
func (a *App) probeServer(ctx context.Context, b backend.Backend) check {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	s := &session.Session{ID: "doctor"}
	if err := b.Provision(ctx, s, backend.Env{}); err != nil {
		return check{name: "server", err: err}
	}
	c := check{name: "server " + s.Addr + " reachable, with bash git tmux curl and a SHA-256 tool (sha256sum or shasum)"}
	v, err := vm.Probe(ctx, connOf(s)) // one attempt: doctor reports reachability, it does not wait out a retry backoff
	if err != nil {
		c.err = err
		return c
	}
	defer v.Close()
	missing, err := v.OutputCtx(ctx, `for t in bash git tmux curl; do command -v "$t" >/dev/null || printf '%s ' "$t"; done; `+sha256Tool)
	switch {
	case err != nil:
		c.err = err
	case missing != "":
		c.err = errors.New("missing: " + missing)
	}
	return c
}
