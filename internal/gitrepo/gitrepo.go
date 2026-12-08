// Package gitrepo checks that the local repo is ready for a remote run and reads its GitHub identity.
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/maci0/rvm-gauntlet/internal/execctx"
	"github.com/maci0/rvm-gauntlet/internal/textbound"
)

// gitTimeout bounds one local git call; without it a hung or prompting git
// (credential ask, lock wait) hangs the caller forever.
const gitTimeout = time.Minute

// maxGitOutputBytes caps one git call's captured stdout+stderr (shared
// budget). Git output here is paths, SHAs and status lines; a runaway git
// must not grow this process without limit while it waits out the timeout.
const maxGitOutputBytes = 32 << 20

// safeGitConfig overrides repo-local config keys that name a command git
// would execute while merely reading the repo (status, rev-parse, log):
// core.fsmonitor runs on status in a cloned repo, core.pager/credential
// helpers and core.sshCommand and hooks run on fetch/log paths. Command-line
// -c wins over local config and over GIT_CONFIG_* env, so pinning them
// here keeps a crafted .git/config from executing code when the operator
// only inspects a checkout. protocol.allow=user keeps local transports
// (fetch from a path) while blocking ext:: transport command execution.
// diff.external and core.attributesFile=<os.DevNull> cover the attribute-driven
// external diff; per-driver filter/textconv/merge commands named in config
// (filter.<name>.clean etc.) are NOT covered by a static prefix: git 2.43
// ignores a wildcard "-c filter.*.clean=" (only a concrete driver name
// wins), and a crafted repo executes filter.<name>.clean on status/add and
// diff.<name>.textconv on diff. GitCtx enumerates those driver names from
// the target repo's config (driverOverrides) and appends a concrete
// override per name. SafeConfigArgs returns a copy of the static prefix
// for the one caller that runs git directly (cli.localObjectsCtx needs a
// stdin pipe GitCtx cannot thread); that caller only runs
// cat-file --batch-check, which executes no drivers, so the static prefix
// suffices there. A copy, so no caller can mutate the shared pin.
func SafeConfigArgs() []string { return append([]string{}, safeGitConfig...) }

// safeGitConfig pins command-bearing keys off. The hooksPath/attributesFile
// values name the platform null device (os.DevNull: /dev/null on Linux/macOS,
// NUL on Windows): a hardcoded /dev/null is a relative path on Windows, where
// git would look for a hooks dir literally named dev/null under the repo —
// harmless today only because no such dir exists there, and a crafted repo
// could plant one. Var, not a literal list, so the values are built once.
var safeGitConfig = []string{
	"-c", "core.fsmonitor=false",
	"-c", "core.pager=cat",
	"-c", "core.hooksPath=" + os.DevNull,
	"-c", "core.sshCommand=ssh -oBatchMode=yes",
	"-c", "credential.helper=",
	"-c", "protocol.allow=user",
	"-c", "diff.external=",
	"-c", "core.attributesFile=" + os.DevNull,
}

// driverOverrides returns overrides neutralizing every filter, diff
// textconv/command and merge driver command configured for the repo args
// would touch: filtering runs on status/add, textconv on diff, an external
// merge driver only if a caller ever merges. Most pins ride -c argv;
// a driver name containing "=" (filter.a=b.clean, addressable via
// attributes as filter=a=b) cannot: git splits a -c argument at its first
// "=", so "-c filter.a=b.clean=cat" sets filter.a, not the a=b driver.
// Those pins ride the GIT_CONFIG_COUNT env tier instead, whose values
// are not split at "=", mirroring scripts/rvm-git-safe.sh. envPins are
// ready GIT_CONFIG_KEY_n=/GIT_CONFIG_VALUE_n= entries plus the COUNT.
// Names are parsed from the repo's own config with the static safe prefix
// (config --list executes nothing) so any driver name, including spaces
// git would reject as an override key, stays inert: a name containing
// characters outside a bare token is skipped — git cannot address such a
// driver by name either.
// Fail-open to "no overrides" when the listing fails: the caller's git
// then reports the same fault (e.g. not a repo) instead of a sanitized
// success the audit path would have to guess at.
func driverOverrides(ctx context.Context, args []string) (overrides []string, envPins []string) {
	cfgArgs := append(append([]string{}, safeGitConfig...), configListArgs(args)...)
	// Scope-tagged listing: only local-scope drivers (this repo's config,
	// including files it includes) are neutralized, so a global/system LFS
	// filter (filter.lfs.*) keeps working on machines that installed it.
	// -z frames entries as scope\0key\nvalue\0: the plain tab/line format
	// lets a value containing "\nlocal\tfilter.x.clean=..." forge a fake
	// local driver line (spurious neutralization of an innocent driver),
	// and truncates a key at its first "=" (a subsection may contain "=").
	scopedArgs := append(append([]string{}, cfgArgs...), "--show-scope", "-z")
	out, err := runGit(ctx, scopedArgs)
	if err != nil {
		return nil, nil
	}
	seen := map[string]bool{}
	add := func(family, name, suffix, val string) {
		// Override key keeps the listing's exact subsection spelling
		// (case-sensitive in git); family/suffix are already the
		// listing's lowercased forms from git, lowercased again only
		// to dedup a listing that repeats them in another case.
		key := strings.ToLower(family) + "." + name + "." + suffix
		if seen[key] {
			return
		}
		seen[key] = true
		if strings.Contains(name, "=") {
			n := len(envPins) / 2
			envPins = append(envPins,
				fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, key),
				fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, val))
			return
		}
		overrides = append(overrides, "-c", key+"="+val)
	}
	// -z reader over the same split: fields alternate scope, key\nvalue.
	// A valueless key field has no "\n" (value absent); an empty value
	// keeps the separator. Index-stepping like asciiEqualFold's callers,
	// a malformed tail (odd trailing scope with no key field) ends the
	// walk instead of inventing an entry.
	fields := strings.Split(out, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		scope, keyField := fields[i], fields[i+1]
		if scope != "local" {
			continue
		}
		// Key is everything before the first newline; the value (which
		// may itself contain newlines, tabs and "=") is never parsed.
		key, _, ok := strings.Cut(keyField, "\n")
		if !ok {
			// Valueless key: the whole field is the key. It still
			// names a driver the repo configured, so neutralize it
			// like any other local entry.
			key = keyField
		}
		// Git lowercases section and variable names but NOT the
		// subsection (driver name): `filter.EvilDrv.clean` and
		// `filter.evildrv.clean` are different drivers, and a `-c`
		// override for the lowercased name does not neutralize the
		// mixed-case one (verified against git config). Lowercasing the
		// whole key would miss every mixed-case driver name. Fold only family/suffix (ASCII
		// letters, via EqualFold on the family) and keep the name's
		// exact spelling in the override key; family/suffix folding is
		// ASCII-only so Turkish İ in a name/family never matches.
		// The subsection (driver name) may itself contain dots: git lists
		// filter.a.b.clean for driver "a.b", and attributes select it as
		// `filter=a.b`. Requiring exactly 3 parts skipped every dotted
		// driver, leaving its command live. Everything between the first
		// and last dot is the name (each component must be a bare token);
		// `-c filter.a.b.clean=cat` is the concrete override git honors; a
		// name containing "=" goes to the env tier instead (see add).
		parts := strings.Split(key, ".")
		if len(parts) < 3 {
			continue
		}
		nameOK := true
		for _, comp := range parts[1 : len(parts)-1] {
			if !validDriverName(comp) {
				nameOK = false
				break
			}
		}
		if !nameOK {
			continue
		}
		family, name, suffix := parts[0], strings.Join(parts[1:len(parts)-1], "."), strings.ToLower(parts[len(parts)-1])
		// Suffix arrives already-lowercased by `git config --list` for
		// the variable part; ToLower here only fires on crafted
		// listings and cannot invent a match for a non-ASCII suffix.
		isFamily := func(want string) bool { return asciiEqualFold(family, want) }
		switch {
		case isFamily("filter"):
			switch suffix {
			case "clean", "smudge":
				add(family, name, suffix, "cat")
			case "process":
				add(family, name, suffix, "")
			}
		case isFamily("diff"):
			switch suffix {
			case "textconv":
				add(family, name, suffix, "cat")
			case "command":
				add(family, name, suffix, "")
			}
		case isFamily("merge"):
			if suffix == "driver" {
				add(family, name, suffix, "")
			}
		}
	}
	if len(envPins) > 0 {
		envPins = append(envPins, fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(envPins)/2))
	}
	return overrides, envPins
}

// asciiEqualFold reports ASCII-only case-insensitive equality: family
// names (filter/diff/merge) and env names are protocol tokens, so
// strings.EqualFold's Unicode folding (ß≈ss, İ≈i̇) must not invent a
// match git's own ASCII folding would not make.
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// validDriverName reports whether name can ride in a driver override
// key ("-c family.name.suffix=" or the env tier): a bare token without
// separators, whitespace or a leading dash. "=" is allowed: a -c key
// cannot carry it (git splits at the first "="), so driverOverrides
// routes such names to the env tier, whose values are not split. The
// subsection keeps its exact case (git does not fold it), so no
// lower-casing happens here.
func validDriverName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if r < 0x21 || r == 0x7f || strings.ContainsRune(" \t\r\n;#\"\\[]", r) {
			return false
		}
	}
	return true
}

// configListArgs picks the repo for the driver listing: the -C directory an
// explicit caller named, else the working directory (git itself resolves
// the repo, including GIT_DIR). A leading -C <dir> pair already in args wins.
func configListArgs(args []string) []string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-C" {
			return []string{"-C", args[i+1], "config", "--list"}
		}
	}
	return []string{"config", "--list"}
}

// sanitizedGitEnv strips the GIT_CONFIG_COUNT/KEY/VALUE env config a caller
// could plant to define a driver the repo listing never sees: env config is
// lower precedence than -c, but a concrete driver override is only learned
// from the listing, so an env-only driver would escape enumeration.
// GIT_CONFIG_GLOBAL/SYSTEM (which file git reads) and GIT_CONFIG_NOSYSTEM
// stay: they are operator configuration — e.g. a global url.insteadOf the
// remote lookup legitimately applies — not per-call command definitions.
// The repo-selection vars (GIT_DIR and peers) stay too: a caller that set
// them asked git to operate there, and driverOverrides lists that same repo.
// Collision-safe comparison without allocating an uppercased copy per
// entry: matches only ASCII-folded equality with want.
func asciiFoldEq(s, want string) bool {
	if len(s) != len(want) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != want[i] {
			return false
		}
	}
	return true
}

func asciiFoldHasPrefix(s, want string) bool {
	if len(s) < len(want) {
		return false
	}
	return asciiFoldEq(s[:len(want)], want)
}

func sanitizedGitEnv() []string {
	env := os.Environ()
	// Fast path: nothing to strip (the common case) — hand back the
	// environ copy without a second filtered allocation. Callers set
	// c.Env only; nothing mutates the slice in place (GitCtx appends
	// envPins, which grows a fresh backing array when cap==len from
	// os.Environ, and runGit only assigns).
	strip := false
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if asciiFoldEq(k, "GIT_CONFIG_COUNT") || asciiFoldEq(k, "GIT_CONFIG_PARAMETERS") ||
			asciiFoldHasPrefix(k, "GIT_CONFIG_KEY_") || asciiFoldHasPrefix(k, "GIT_CONFIG_VALUE_") {
			strip = true
			break
		}
	}
	if !strip {
		return env
	}
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		// ASCII-only fold: env names are protocol tokens, and
		// strings.ToUpper folds İ/ß into sequences git's own name
		// matching never produces.
		switch {
		case asciiFoldEq(k, "GIT_CONFIG_COUNT"), asciiFoldEq(k, "GIT_CONFIG_PARAMETERS"):
			continue
		case asciiFoldHasPrefix(k, "GIT_CONFIG_KEY_"), asciiFoldHasPrefix(k, "GIT_CONFIG_VALUE_"):
			continue
		}
		out = append(out, kv)
	}
	return out
}

// runGit runs git with argv (already safe-prefixed) and returns stdout capped
// like GitCtx's; used only for the driver listing.
func runGit(ctx context.Context, argv []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	var out, errb bytes.Buffer
	outW := textbound.NewBoundedWriter(&out, maxGitOutputBytes)
	errW := textbound.NewBoundedWriter(&errb, textbound.ErrorSnippetBytes)
	c := execctx.Command(ctx, "git", argv...)
	c.Stdout, c.Stderr = outW, errW
	c.Env = sanitizedGitEnv()
	if err := c.Run(); err != nil {
		return "", err
	}
	if oerr := outW.Err(); oerr != nil {
		return "", oerr
	}
	return out.String(), nil
}

// GitCtx runs the git CLI; there is no git API to call instead without vendoring a git implementation.
// Only the trailing newline git appends is removed (LF, or CRLF from a
// Windows-line-ending git): a repo path or branch may legally start or
// end with a space or a Unicode space (e.g. " café" or a branch named "\u00a0lead"), and
// strings.TrimSpace would silently rename it.
// GitCtx is bounded by ctx (and gitTimeout when ctx has no deadline sooner).
func GitCtx(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	var out, errb bytes.Buffer
	// stdout gets the full budget (every caller here parses it); stderr
	// keeps only a display snippet, capped separately so a verbose git
	// cannot spend the budget twice.
	outW := textbound.NewBoundedWriter(&out, maxGitOutputBytes)
	errW := textbound.NewBoundedWriter(&errb, textbound.ErrorSnippetBytes)
	// Subcommands that never invoke filter/textconv/merge drivers (they
	// read refs, object ids or config only) skip the config listing:
	// driverOverrides spawns a whole extra `git config --list` process per
	// GitCtx call, and a launch's CheckCtx alone makes ~7 GitCtx calls.
	// Every other subcommand (status, diff, add, log -p, ...) pays the
	// listing exactly as before.
	sub := gitSubcommand(args)
	var overrides, envPins []string
	if !driverFreeSubcommand(sub) {
		overrides, envPins = driverOverrides(ctx, args)
	}
	c := execctx.Command(ctx, "git", append(append(append([]string{}, safeGitConfig...), overrides...), args...)...)
	c.Stdout, c.Stderr = outW, errW
	c.Env = append(sanitizedGitEnv(), envPins...)
	// Never echo argv: callers pass "-C <repo>" and refspecs, and the repo
	// path names the user (same rule as ls/doctor: no free-form values in
	// shareable errors). The git subcommand alone keeps the error readable;
	// the stderr snippet has $HOME collapsed for the same reason.
	label := textbound.SingleLine(sub)
	if err := c.Run(); err != nil {
		if oerr := outW.Err(); oerr != nil {
			return "", fmt.Errorf("git %s: %w: %s", label, oerr, textbound.RedactHome(textbound.Snippet(errb.String())))
		}
		return "", fmt.Errorf("git %s: %w: %s", label, err, textbound.RedactHome(textbound.Snippet(errb.String())))
	}
	if oerr := outW.Err(); oerr != nil {
		return "", fmt.Errorf("git %s: %w", label, oerr)
	}
	return strings.TrimSuffix(strings.TrimSuffix(out.String(), "\n"), "\r"), nil
}

// gitSubcommand returns the first non-flag arg, skipping "-C <dir>" /
// "-c <k=v>" pairs whose values are paths or config. "" if none.
func gitSubcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-C" || a == "-c" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	return ""
}

// driverFreeSubcommand reports whether sub runs no filter, textconv or
// merge driver named by repo config, so enumerating driver overrides for
// it buys nothing: rev-parse/rev-list resolve refs and object ids,
// config reads settings, remote/for-each-ref list refs, cat-file reads
// objects by hash. Kept narrow on purpose: only the subcommands this
// package and its callers actually run on driver-free paths.
// status/diff/add/log/checkout and anything unknown default to the
// listing (fail-safe: pay a subprocess, never skip a neutralization
// that mattered).
func driverFreeSubcommand(sub string) bool {
	switch sub {
	case "rev-parse", "rev-list", "config", "remote", "for-each-ref", "cat-file":
		return true
	}
	return false
}

// TopCtx returns the root of the repo containing the working directory, bounded by ctx.
func TopCtx(ctx context.Context) (string, error) { return GitCtx(ctx, "rev-parse", "--show-toplevel") }

var githubRemote = regexp.MustCompile(`^(?:https://|ssh://)?(?:git@)?github\.com[:/]([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// parseGitHubRemote returns owner/name for a github.com remote URL.
func parseGitHubRemote(url string) (string, bool) {
	m := githubRemote.FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	// session.validate rejects "." / ".." components (path traversal in
	// later path/URL interpolation); refuse them here so Check never
	// hands out a repo that cannot persist. The regex alone accepts
	// "maci0/..git" as name "." (the .git suffix strips to ".").
	owner, name, _ := strings.Cut(m[1], "/")
	if owner == "." || owner == ".." || name == "." || name == ".." {
		return "", false
	}
	return m[1], true
}

// ValidBranch reports whether name is safe as a git branch argv word.
func ValidBranch(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".") {
		return false
	}
	if strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") || name == "@" {
		return false
	}
	// textbound.HasControl refuses C1 controls and invisible format runes
	// (variation selectors stay accepted — a legit emoji branch carries
	// U+FE0F): Check is the early, named gate, and a branch it accepts must
	// be able to Save.
	if textbound.HasControl(name) {
		return false
	}
	for _, r := range name {
		if strings.ContainsRune(" ~^:?*[\\", r) {
			return false
		}
	}
	return true
}

// Info identifies the repo a run starts from.
type Info struct {
	Top    string // local root
	Branch string
	Repo   string // owner/name on GitHub
}

// CheckCtx enforces what a remote run needs: a clean tree, because the VM clones the remote
// branch and local uncommitted work would not be there, a non-detached branch with no unpushed
// commits (same reason) and a GitHub origin.
// CheckCtx is bounded by ctx.
func CheckCtx(ctx context.Context) (Info, error) {
	var r Info
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	top, err := TopCtx(ctx)
	if err != nil {
		return r, fmt.Errorf("not in a git repo: %w", err)
	}
	r.Top = top
	st, err := GitCtx(ctx, "-C", top, "status", "--porcelain")
	if err != nil {
		return r, err
	}
	if st != "" {
		return r, errors.New("uncommitted changes: commit or stash them first (the VM clones the remote, so uncommitted work would not be there)")
	}
	if r.Branch, err = GitCtx(ctx, "-C", top, "rev-parse", "--abbrev-ref", "HEAD"); err != nil {
		return r, err
	}
	if r.Branch == "HEAD" {
		return r, errors.New("detached HEAD: check out a branch first")
	}
	// A branch is later an argv word on the machine (clone --branch, checkout).
	// A leading '-' would be read as a git option there (including
	// --upload-pack= command execution via fetch/clone), so refuse before
	// any session or remote command is built from it.
	if !ValidBranch(r.Branch) {
		return r, fmt.Errorf("bad branch name %q", r.Branch)
	}
	if _, err := GitCtx(ctx, "-C", top, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
		return r, fmt.Errorf("branch %s has no upstream; push it first: %w", r.Branch, err)
	}
	ahead, err := GitCtx(ctx, "-C", top, "rev-list", "--max-count=1", "@{u}..HEAD")
	if err != nil {
		return r, err
	}
	if ahead != "" {
		return r, fmt.Errorf("branch %s has unpushed commits; the VM clones the remote, push first", r.Branch)
	}
	origin, err := GitCtx(ctx, "-C", top, "remote", "get-url", "origin")
	if err != nil {
		return r, fmt.Errorf("no origin remote: %w", err)
	}
	repo, ok := parseGitHubRemote(origin)
	if !ok {
		return r, errors.New("origin is not a GitHub repo")
	}
	r.Repo = repo
	return r, nil
}
