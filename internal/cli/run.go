package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"

	"github.com/maci0/sortie/internal/backend"
	"github.com/maci0/sortie/internal/github"
	"github.com/maci0/sortie/internal/gitrepo"
	"github.com/maci0/sortie/internal/ntfy"
	"github.com/maci0/sortie/internal/remote"
	"github.com/maci0/sortie/internal/session"
	"github.com/maci0/sortie/internal/textbound"
	"github.com/maci0/sortie/internal/vm"
)

// rollbackTimeout bounds the cleanup after a failed or interrupted launch.
const rollbackTimeout = 2 * time.Minute

// setupTimeout bounds setup.sh, which clones and fetches on the machine: a stalled
// clone (silent peer, hung network) must not pin launch forever with no error.
const setupTimeout = 15 * time.Minute

// launch is everything a run needs that can be checked before any machine starts.
type launch struct {
	flags             runFlags
	info              gitrepo.Info
	base              string
	backend           backend.Backend
	pubKey            []byte
	microagentConfig  string
	gitName, gitEmail string
	gh                *github.Client
	gauntlet, micro   string // verified local binaries
	gauntletSum, mSum string
	gauntletTag, mTag string
	profileScript     []byte // script profiles: the script launch.sh runs
	envFile           []byte // script profiles: the validated --env-file, nil when none
}

func (a *App) run(ctx context.Context, args []string) error {
	f, err := parseRunFlags(args)
	if err != nil {
		return err
	}
	if f.help {
		a.cmdHelp("up")
		return nil
	}
	// Validate the backend name before the terminal check: a typo in
	// SORTIE_BACKEND/--backend is a configuration error, and reporting
	// "attaching needs a terminal" first would send the operator to fix
	// their terminal instead of their backend. prepare() calls
	// backend.New first thing, so validating here costs one map lookup.
	// It also precedes the state gate below: an unknown backend is a
	// usage error (exit 2), like the flag errors above, not a state error.
	if _, err := backend.New(f.backend, f.options()); err != nil {
		return usageErrf("%s", err.Error())
	}
	// The launch is store-backed (start saves a session): the relative
	// XDG_STATE_HOME gate lives here, after the usage checks above, so a
	// up usage error (exit 2) and --help win over it — exactly
	// the order the FlagSet/store commands get from dispatch.
	if a.storeFromEnv {
		if err := session.StateDirErr(); err != nil {
			return err
		}
	}
	if !f.detach && a.realOut && (!term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd()))) {
		if f.profile == remote.ProfileShell {
			return withKind(kindTTYRequired, errors.New("opening a shell needs a terminal; start with --detach and connect with sortie ssh ID"))
		}
		return withKind(kindTTYRequired, errors.New("attaching needs a terminal; start detached with --detach and follow with 'sortie wait' or 'sortie logs'"))
	}
	l, err := a.prepare(ctx, f)
	if err != nil {
		return err
	}
	s, err := a.start(ctx, l)
	if err != nil {
		return err
	}
	switch {
	case !s.Runs():
		a.step("machine ready in session %s (connect: sortie ssh %s)", s.ID, s.ID)
	case !s.Gauntlet():
		a.step("profile %s running in session %s (log: sortie logs, detach: Ctrl-b d, stop: sortie rm)", s.Profile, s.ID)
	default:
		a.step("gauntlet running in session %s (detach: Ctrl-b d, reattach: sortie attach, stop: sortie rm)", s.ID)
	}
	if f.detach {
		if a.json {
			return a.emit(struct {
				ID      string `json:"id"`
				Backend string `json:"backend"`
				Profile string `json:"profile"`
			}{s.ID, s.Backend, s.ProfileName()})
		}
		return nil
	}
	return a.attach(ctx, s)
}

// prepare checks every local precondition and downloads the releases before a machine is started, so a
// mistake costs nothing.
func (a *App) prepare(ctx context.Context, f runFlags) (*launch, error) {
	l := &launch{flags: f}
	var err error
	if l.backend, err = backend.New(f.backend, f.options()); err != nil {
		return nil, err
	}
	if f.profile == "" || f.backend == "grok" {
		if l.info, err = gitrepo.CheckCtx(ctx); err != nil {
			return nil, err
		}
	}
	switch {
	case f.profile == "":
		if l.base, err = gitrepo.GitCtx(ctx, "-C", l.info.Top, "rev-parse", "HEAD"); err != nil {
			return nil, err
		}
	case f.backend == "agy":
		if l.info.Top, err = os.Getwd(); err != nil {
			return nil, err
		}
	}
	if err := vm.KeyPathErr(); err != nil {
		return nil, err
	}
	if !l.backend.Cloud() {
		if err := vm.AgentSockErr(); err != nil {
			return nil, err
		}
	}
	if l.backend.Cloud() {
		// The VM authorizes only this key's public half. Derive it from the
		// private key (vm.FileKeyPubAndErr) instead of trusting the sibling .pub:
		// a mismatched .pub would provision a VM no dial can authenticate to,
		// failing only after agent launch + VM boot. Derivation fails fast
		// here, before anything starts. ValidatePubKey still gates the line
		// for prompt embedding.
		pub, err := vm.FileKeyPubAndErr()
		if err != nil {
			return nil, err
		}
		if _, err := backend.ValidatePubKey(pub, vm.KeyPath()); err != nil {
			return nil, err
		}
		l.pubKey = []byte(pub)
	} else if err := vm.HasUsableKey(); err != nil {
		// The ssh backend offers the key file plus ssh-agent keys; check at prepare time
		// (before downloads and any machine work) that at least one credential exists,
		// instead of starting a session that can only fail at its first dial.
		return nil, err
	}
	if f.profile != "" {
		return l, l.readProfile()
	}
	l.microagentConfig = microagentConfig()
	if err := microagentConfigErr(); err != nil {
		return nil, err
	}
	if err := checkMicroagentConfig(l.microagentConfig); err != nil {
		return nil, err
	}
	// One config read for both identity values: two GitCtx calls would
	// spawn two git processes (plus two sanitizedGitEnv copies) for what
	// `git config --get-regexp` answers in one. Missing keys are named
	// individually below, preserving the per-key error each caller had.
	// -z frames entries as key\nvalue\0: without it a value containing a
	// newline (legal git config, e.g. user.name "a\nb") is truncated at
	// the first line break and the rest silently dropped, so the machine
	// commits under a different identity than the local repo resolves.
	cfg, cerr := gitrepo.GitCtx(ctx, "-C", l.info.Top, "config", "--get-regexp", "-z", `^user\.(name|email)$`)
	if cerr != nil && !gitConfigNoMatch(cerr) {
		return nil, fmt.Errorf("read git identity: %w", cerr)
	}
	l.gitName, l.gitEmail = parseGitIdentity(cfg)
	if l.gitName == "" {
		return nil, errors.New("git user.name is not set; commits on the machine need it")
	}
	if l.gitEmail == "" {
		return nil, errors.New("git user.email is not set; commits on the machine need it")
	}
	token, err := github.TokenCtx(ctx)
	if err != nil {
		return nil, err
	}
	l.gh = github.New(token).WithNow(a.Now).WithSleep(a.Sleep)
	cache, err := cacheDir()
	if err != nil {
		return nil, err
	}
	a.step("fetching latest gauntlet and microagent releases")
	// Independent downloads: run both at once instead of paying each round trip in series.
	var wg sync.WaitGroup
	var gErr, mErr error
	wg.Go(func() { l.gauntlet, l.gauntletTag, l.gauntletSum, gErr = l.gh.FetchLatest(ctx, github.Gauntlet, cache) })
	wg.Go(func() { l.micro, l.mTag, l.mSum, mErr = l.gh.FetchLatest(ctx, github.Microagent, cache) })
	wg.Wait()
	if err := errors.Join(gErr, mErr); err != nil {
		return nil, err
	}
	return l, nil
}

// parseGitIdentity parses NUL-framed `git config --get-regexp -z` output
// (key\nvalue\0 per entry, last matching scope wins as git lists in
// system→global→local order). A valueless key arrives as a bare key with
// no newline: skip it, leaving the "" missing-key path below to report.
// Malformed trailing fragments likewise leave earlier values intact.
// gitConfigNoMatch reports whether err is git's exit-1 "no entries matched"
// from a --get-regexp config read (both keys unset): a real absence, not a
// read failure. Anything else (ctx done, git missing, bad config) is a
// failure the caller must see, not a missing identity.
func gitConfigNoMatch(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == 1
}

func parseGitIdentity(cfg string) (name, email string) {
	for entry := range strings.SplitSeq(cfg, "\x00") {
		key, val, ok := strings.Cut(entry, "\n")
		if !ok {
			continue
		}
		switch key {
		case "user.name":
			name = val
		case "user.email":
			email = val
		}
	}
	return name, email
}

func microagentConfig() string {
	// A path env, so ASCII trim only like SORTIE_SSH_KEY/XDG_CACHE_HOME
	// (vm.KeyPath): TrimEnvToken's Unicode trim would silently rewrite
	// a leading-NBSP path onto the different file past it, instead of
	// naming it (checkMicroagentConfig then refuses it as relative).
	if p := strings.Trim(os.Getenv("MICROAGENT_CONFIG"), " \t\r\n"); p != "" {
		return p
	}
	home, herr := textbound.HomeDir()
	if herr != nil {
		// No home to anchor to: a temp-dir anchor would silently use
		// (and upload) whatever config sits there instead of the
		// operator's. Anchor under a nonexistent path so
		// checkMicroagentConfig fails naming the default;
		// microagentConfigErr reports the cause.
		return filepath.Join(os.TempDir(), "sortie-no-home", ".microagent", "config.toml")
	}
	return filepath.Join(home, ".microagent", "config.toml")
}

// microagentConfigErr reports a default microagent config with no home
// to anchor it to (MICROAGENT_CONFIG unset/blank and HomeDir failing):
// the temp-dir anchor above names no operator config, so a launch must
// refuse rather than upload an unrelated file. An explicit
// MICROAGENT_CONFIG needs no home.
func microagentConfigErr() error {
	if p := strings.Trim(os.Getenv("MICROAGENT_CONFIG"), " \t\r\n"); p != "" {
		return nil
	}
	if _, err := textbound.HomeDir(); err != nil {
		return fmt.Errorf("no home directory for the default microagent config (set HOME or MICROAGENT_CONFIG to an absolute path)")
	}
	return nil
}

// checkMicroagentConfig requires p to name a readable regular file: the
// launch reads the config only at install time, after a cloud VM has been
// provisioned and an agent started, so a directory (or other non-file, or
// an unreadable file) at the configured path must fail here — before
// anything starts — not after the machine is up. doctor runs the same
// check, so its "microagent config" line predicts prepare() exactly. It
// opens no-follow like install's uploadCfg: a symlinked config passed here
// but failed at install, after provisioning, the exact late failure this
// check exists to prevent.
func checkMicroagentConfig(p string) error {
	if !filepath.IsAbs(p) {
		return fmt.Errorf("microagent config at %s is relative (set an absolute path in MICROAGENT_CONFIG or unset it)", textbound.DisplayPath(p))
	}
	f, err := textbound.OpenNoFollowRegular(p)
	if err != nil {
		return fmt.Errorf("microagent config at %s: %w (run microagent setup, or set MICROAGENT_CONFIG)", textbound.DisplayPath(p), textbound.RedactFSErr(err))
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("microagent config at %s: %w (make it readable, or set MICROAGENT_CONFIG)", textbound.DisplayPath(p), textbound.RedactFSErr(err))
	}
	return nil
}

// start creates the session and brings the run up. On any failure, or Ctrl-C, it undoes what it did:
// releases the machine, deletes the deploy key and forgets the session.
func (a *App) start(ctx context.Context, l *launch) (s *session.Session, err error) {
	// Created is persisted and later compared with time.Since; store the UTC instant (no monotonic
	// reading, no host zone) so the value is identical whatever TZ the host or a later run has.
	now := a.now().UTC().Round(0)
	// Bounded: NewID has second resolution, so collisions mean same-second (or clock-stepped-back)
	// runs; advancing one second per try would otherwise spin for up to a repeated DST hour.
	// SaveNew links atomically, so a concurrent process that wins the same ID is retried, not clobbered.
	for range 3600 {
		s = &session.Session{
			ID: session.NewID(now), Backend: l.flags.backend, Repo: l.info.Repo, Dir: l.info.Top, Branch: l.info.Branch,
			Base: l.base, Args: l.flags.gauntlet, Keep: l.flags.keep, Profile: l.flags.profile, Image: l.flags.image, Created: now,
			SortieVersion: a.Version, GauntletVersion: l.gauntletTag, MicroagentVersion: l.mTag,
		}
		if s.Gauntlet() {
			s.Workdir = backend.Workdir(l.backend, s)
		}
		err := a.Store.SaveNew(s)
		if err == nil {
			break
		}
		if !errors.Is(err, session.ErrExists) {
			return nil, err
		}
		now = now.Add(time.Second)
		s = nil
	}
	if s == nil {
		return nil, errors.New("no free session id after 3600 attempts (clock stuck?)")
	}
	defer func() {
		if err != nil {
			a.rollback(s, l)
		}
	}()

	var keyPEM []byte
	if !s.Gauntlet() {
		a.step("starting a %s machine for profile %s (session %s)", s.Backend, s.Profile, s.ID)
	} else {
		var keyPub string
		keyPEM, keyPub, err = a.newDeployKey(s.ID)
		if err != nil {
			return s, err
		}
		kid, kerr := l.gh.AddDeployKey(ctx, s.Repo, "sortie "+s.ID, keyPub)
		if kerr != nil {
			// Lost-response reconcile: the POST may have created the key
			// server-side while its reply (or AddDeployKey's own reconcile
			// list) failed. Proceeding without the id would leak a write key
			// no rm/rollback can ever delete, since the session never records
			// it. One list by title+pubkey adopts it if it exists; only a key
			// that truly was not created degrades to keyless.
			if found, ferr := l.gh.FindDeployKey(ctx, s.Repo, "sortie "+s.ID, keyPub); ferr == nil && found != 0 {
				kid, kerr = found, nil
			}
		}
		if kerr != nil {
			fmt.Fprintf(a.Err, "warning: no deploy key (%s); the machine clones and pushes with whatever GitHub access it has (on Grok: a token that expires an hour after boot)\n", textbound.SingleLine(textbound.RedactHome(kerr.Error())))
			keyPEM = nil
		} else {
			s.DeployKeyID = kid
			if err := a.Store.Save(s); err != nil {
				return s, err
			}
		}

		a.step("starting a %s machine for %s@%s (session %s)", s.Backend, s.Repo, s.Branch, s.ID)
	}
	perr := l.backend.Provision(ctx, s, backend.Env{
		PubKey: string(l.pubKey), Notify: ntfy.Default().WithSleep(a.Sleep).WithNow(a.Now), Log: a.errWriter(), Persist: a.Store.Save,
		TopicReader: a.TopicReader, Now: a.Now, Message: l.flags.message, BootTailcat: func() bool { return a.soleLaunch(s) },
	})
	if err := a.Store.Save(s); err != nil { // records the agent even when Provision failed, for cleanup
		return s, errors.Join(perr, err)
	}
	if perr != nil {
		return s, perr
	}

	if !s.Gauntlet() {
		a.step("connecting to the machine")
	} else {
		a.step("connecting and installing gauntlet %s, microagent %s", l.gauntletTag, l.mTag)
	}
	v, err := vm.Dial(ctx, connOf(s))
	if err != nil {
		return s, err
	}
	defer v.Close()
	if l.backend.Cloud() { // tells the agent someone connected, so it holds the VM past orphanAfter
		// Synced: unsynced, a VM crash before the flush rolls the marker
		// back and the agent ends its turn orphanAfter past boot while
		// the install it interrupted is still needed — the surviving
		// session then points at a recycled VM.
		if err := v.RunCtx(ctx, "touch "+backend.ConnectedFile+" && sync", nil, nil, nil); err != nil {
			return s, err
		}
	}
	if !s.Runs() {
		return s, ctx.Err()
	}
	if !s.Gauntlet() {
		return s, errors.Join(a.launchProfile(ctx, v, s, l), ctx.Err())
	}
	if err := a.install(ctx, v, s, l, keyPEM); err != nil {
		return s, err
	}
	a.step("preparing the checkout at %s", s.Workdir)
	setupCtx, setupCancel := context.WithTimeout(ctx, setupTimeout)
	err = v.RunCtx(setupCtx, "bash "+remote.Path(sessionDirPath(s)+"/setup.sh"), nil, a.errWriter(), a.errWriter())
	setupCancel()
	if err != nil {
		return s, fmt.Errorf("setup on the machine failed: %w", err)
	}
	return s, ctx.Err()
}

// install uploads the session's files into its directory on the machine.
func (a *App) install(ctx context.Context, v *vm.VM, s *session.Session, l *launch, keyPEM []byte) error {
	d := sessionDirPath(s)
	vars := remote.Vars{
		ID: s.ID, Dir: d, Repo: s.Repo, Branch: s.Branch, Workdir: s.Workdir,
		GitName: l.gitName, GitEmail: l.gitEmail, HaveKey: keyPEM != nil, Keep: s.Keep,
		Cloud: l.backend.Cloud(), Release: backend.ReleaseFile, Args: s.Args,
		Ready: backend.ReadyFile, ReadyWait: int(backend.ReadyWait.Seconds()),
	}
	files := []upload{
		{d + "/vars", 0o600, vars.Render()},
		{d + "/setup.sh", 0o700, remote.Setup()},
		{d + "/run.sh", 0o700, remote.Run()},
		{d + "/known_hosts", 0o600, []byte(github.HostKey + "\n")},
	}
	if keyPEM != nil {
		files = append(files, upload{d + "/deploy_key", 0o600, keyPEM})
	}
	// Every upload here is independent (distinct paths, one shared SSH connection): run them
	// concurrently instead of paying each transfer's round trips in series.
	// One open per upload job: concurrent jobs sharing one *os.File would
	// split its bytes between sessions (a file offset is shared). Opening
	// (not ReadFile) streams the config bounded by UploadCtx's byte budget,
	// so a runaway config is never buffered whole locally nor sent whole.
	jobs := make([]func() error, 0, len(files)+3)
	for _, f := range files {
		jobs = append(jobs, func() error { return v.UploadCtx(ctx, f.path, f.mode, bytes.NewReader(f.data)) })
	}
	uploadCfg := func() error {
		// No-follow: the config carries secrets; a symlinked
		// MICROAGENT_CONFIG target must not substitute a planted file
		// for the operator's own config (checkMicroagentConfig only
		// proves readability at prepare time, not the final component).
		cf, err := textbound.OpenNoFollowRegular(l.microagentConfig)
		if err != nil {
			return err
		}
		defer cf.Close()
		return v.UploadCtx(ctx, d+"/microagent.toml", 0o600, cf)
	}
	jobs = append(jobs,
		func() error { return v.UploadVerifiedCtx(ctx, l.gauntlet, d+"/bin/gauntlet", 0o755, l.gauntletSum) },
		func() error { return v.UploadVerifiedCtx(ctx, l.micro, d+"/bin/microagent", 0o755, l.mSum) },
		uploadCfg,
	)
	var wg sync.WaitGroup
	errs := make([]error, len(jobs))
	for i, job := range jobs {
		wg.Go(func() { errs[i] = job() })
	}
	wg.Wait()
	return errors.Join(errs...)
}

// rollback undoes a failed launch on a fresh context, so it also runs after Ctrl-C.
func (a *App) rollback(s *session.Session, l *launch) {
	a.step("launch failed; cleaning up session %s", s.ID)
	ctx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
	defer cancel()
	var errs []error
	if s.Addr != "" && !l.backend.Cloud() && s.Runs() {
		v, err := vm.Dial(ctx, connOf(s))
		if err != nil {
			errs = append(errs, fmt.Errorf("wipe session %s on the machine: dial: %w", s.ID, err))
		} else {
			if err := v.RunCtx(ctx, wipeCmd(s, false), nil, a.errWriter(), a.errWriter()); err != nil {
				errs = append(errs, fmt.Errorf("wipe session %s on the machine: %w", s.ID, err))
			}
			v.Close()
		}
	}
	if err := l.backend.Release(ctx, s); err != nil {
		errs = append(errs, fmt.Errorf("release %s: %w", s.Agent, err))
	}
	if s.DeployKeyID != 0 {
		if err := l.gh.DeleteDeployKey(ctx, s.Repo, s.DeployKeyID); err != nil {
			errs = append(errs, fmt.Errorf("deploy key %d: %w", s.DeployKeyID, err))
		}
	}
	// Same sweep as rm: covers a key created server-side whose ID never
	// reached the session file (kill in the POST-to-Save window), which
	// delete-by-ID above cannot name. Idempotent on rerun.
	if s.Gauntlet() {
		if _, err := l.gh.DeleteDeployKeysByTitle(ctx, s.Repo, "sortie "+s.ID); err != nil {
			errs = append(errs, fmt.Errorf("deploy key sweep: %w", err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintf(a.Err, "warning: cleanup incomplete, session %s kept so sortie rm can retry: %s\n", s.ID, textbound.SingleLine(textbound.RedactHome(err.Error())))
		return
	}
	if err := a.Store.Remove(s.ID); err != nil {
		fmt.Fprintf(a.Err, "warning: %s\n", textbound.SingleLine(textbound.RedactHome(err.Error())))
	}
}

// stopRunCmd stops the tmux session and any container it started.
func stopRunCmd(s *session.Session) string {
	target := tmuxTarget(s)
	stop := fmt.Sprintf("if tmux has-session -t %s 2>/dev/null; then tmux kill-session -t %s; fi", target, target)
	if s.Image == "" {
		return stop
	}
	filter := remote.Quote("name=^/sortie-" + s.ID + "$")
	// Killing the attached client does not guarantee that the Docker daemon
	// stopped the container. Confirm the named container is gone before wiping.
	return stop + " && { sortie_docker() { docker \"$@\"; }; " +
		"if ! docker info >/dev/null 2>&1; then sortie_docker() { sudo -n docker \"$@\"; }; fi; " +
		"containers=$(sortie_docker ps -aq --filter " + filter + ") && " +
		"if [ -n \"$containers\" ]; then sortie_docker stop \"$containers\" >/dev/null || " +
		"{ containers=$(sortie_docker ps -aq --filter " + filter + ") && [ -z \"$containers\" ]; }; fi; }"
}

// wipeCmd rolls back a launch, including any process started before the failure.
func wipeCmd(s *session.Session, cloud bool) string {
	return "{ " + stopRunCmd(s) + "; } && " + removeSessionCmd(s, cloud)
}

func removeSessionCmd(s *session.Session, cloud bool) string {
	cmd := "rm -rf " + qSessionDir(s)
	if cloud {
		// Synced: the release file is the only signal that ends the cloud
		// agent's turn; unsynced it can roll back on a VM crash while rm
		// already deleted the session (and its local record), stranding
		// the VM holding a quota slot. rm -rf needs no sync: the wiped
		// dir must stay gone, and a rollback resurrecting it only leaves
		// debris a retry re-wipes, never data loss.
		cmd += " && touch " + backend.ReleaseFile + " && sync"
	}
	return cmd
}

// newDeployKey makes a fresh ed25519 key pair for one session's GitHub access.
// Production entropy is crypto/rand; App.KeyReader (simulation only, nil in
// production wiring) seeds it so a replayed run reproduces the same keypair.
func newDeployKey(id string) (privPEM []byte, pub string, err error) {
	pk, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	block, err := ssh.MarshalPrivateKey(sk, "sortie "+id)
	if err != nil {
		return nil, "", err
	}
	sp, err := ssh.NewPublicKey(pk)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}

// newDeployKeyFrom is newDeployKey over r. Exported only within the package as
// the simulation seam; production wiring always passes crypto/rand via App.
// ssh.MarshalPrivateKeyWithPassphrase draws its randomness from crypto/rand
// directly (checkints/padding), bypassing r, so a seeded PEM would differ
// byte-for-byte between replays. Marshal deterministically from the seeded
// key instead: ed25519.GenerateKey(r) fixes pk/sk, and the OpenSSH private
// block below is a pure function of sk (checkints derived from sk, padding
// is the fixed 1,2,3... sequence MarshalPrivateKey itself emits).
func newDeployKeyFrom(id string, r io.Reader) (privPEM []byte, pub string, err error) {
	pk, sk, err := ed25519.GenerateKey(r)
	if err != nil {
		return nil, "", err
	}
	block, err := marshalEd25519PrivateKey(sk, pk, "sortie "+id)
	if err != nil {
		return nil, "", err
	}
	sp, err := ssh.NewPublicKey(pk)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}

// newDeployKeyOnApp makes a keypair through App.KeyReader; nil (production) stays crypto/rand.
func (a *App) newDeployKey(id string) (privPEM []byte, pub string, err error) {
	if a.KeyReader == nil {
		return newDeployKey(id)
	}
	return newDeployKeyFrom(id, a.KeyReader)
}

// marshalEd25519PrivateKey renders sk in OpenSSH private-key format as a pure
// function of (sk, pk, comment) — same wire format ssh.MarshalPrivateKey
// produces, but with checkints derived from sk instead of crypto/rand, so a
// seeded reader replays the PEM byte-for-byte. Production never calls this:
// newDeployKey keeps ssh.MarshalPrivateKey over crypto/rand.
func marshalEd25519PrivateKey(sk ed25519.PrivateKey, pk ed25519.PublicKey, comment string) (*pem.Block, error) {
	if len(sk) != ed25519.PrivateKeySize || len(pk) != ed25519.PublicKeySize {
		return nil, errors.New("bad ed25519 key size")
	}
	// checkints: MarshalPrivateKey draws two random uint32s; here derive both
	// from sk so replay is deterministic. Any equal pair is valid (parsers
	// only check they match each other and the embedded pubkey matches sk).
	chk := binary.BigEndian.Uint32(sk[:4])
	var body []byte
	putU32 := func(v uint32) { var b [4]byte; binary.BigEndian.PutUint32(b[:], v); body = append(body, b[:]...) }
	putStr := func(b []byte) { putU32(uint32(len(b))); body = append(body, b...) }
	putU32(chk)
	putU32(chk)
	putStr([]byte("ssh-ed25519"))
	putStr(pk)
	putStr(sk) // OpenSSH ed25519 private blob is the 64-byte seed||pub key
	putStr([]byte(comment))
	for pad := byte(1); len(body)%8 != 0; pad++ {
		body = append(body, pad)
	}
	var raw []byte
	put := func(b []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(b)))
		raw = append(raw, n[:]...)
		raw = append(raw, b...)
	}
	const magic = "openssh-key-v1\x00"
	raw = append(raw, magic...)
	put([]byte("none"))
	put([]byte("none"))
	put([]byte(""))
	putU32raw := func(v uint32) { var b [4]byte; binary.BigEndian.PutUint32(b[:], v); raw = append(raw, b[:]...) }
	putU32raw(1)
	put(pk)
	put(body)
	return &pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: raw}, nil
}

// soleLaunch reports whether s is the only launch for its repo still waiting for an address. A Grok
// environment is per repo, so only then may provisioning put s's tailcat start in it. The window is
// backend.BootWindow (AddressTimeout + 5m), so the two bounds cannot drift apart.
func (a *App) soleLaunch(s *session.Session) bool {
	all, err := a.Store.List()
	if err != nil {
		// Fail closed (no boot terminal) but say why: a corrupt store
		// file silently disabling boot-tailcat reads as "grok is slow",
		// not as the store error the operator must fix. List already
		// names corrupt files in its error.
		if a.Err != nil && !errors.Is(err, os.ErrNotExist) {
			a.writeErrLocked(fmt.Sprintf("warning: cannot list sessions to gate the Grok boot terminal (%s); the agent will start tailcat instead\n", textbound.SingleLine(textbound.RedactHome(err.Error()))))
		}
		return false
	}
	now := a.now()
	for _, o := range all {
		if o.ID == s.ID || o.Repo != s.Repo || o.Backend != s.Backend || o.Addr != "" {
			continue
		}
		// A zero Created (legacy/minimal) has no instant to judge: treat
		// it as crashed, never as pending forever. A future Created
		// (clock step) clamps like sessionAgeAt: negative age is pending.
		if o.Created.IsZero() {
			continue
		}
		if now.Sub(o.Created) < backend.BootWindow() {
			return false
		}
	}
	return true
}
