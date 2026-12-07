// Package gitrepo checks that the local repo is ready for a remote run and reads its GitHub identity.
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
// SafeConfigArgs exports the prefix for the one caller that runs git
// directly (cli.localObjectsCtx needs a stdin pipe GitCtx cannot thread).
var SafeConfigArgs = safeGitConfig

var safeGitConfig = []string{
	"-c", "core.fsmonitor=false",
	"-c", "core.pager=cat",
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.sshCommand=ssh -oBatchMode=yes",
	"-c", "credential.helper=",
	"-c", "protocol.allow=user",
}

// GitCtx runs the git CLI; there is no git API to call instead without vendoring a git implementation.
// Only the trailing newline git appends is removed: a repo path or branch may legally start or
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
	c := execctx.Command(ctx, "git", append(append([]string{}, safeGitConfig...), args...)...)
	c.Stdout, c.Stderr = outW, errW
	// Never echo argv: callers pass "-C <repo>" and refspecs, and the repo
	// path names the user (same rule as ls/doctor: no free-form values in
	// shareable errors). The git subcommand alone keeps the error readable;
	// the stderr snippet has $HOME collapsed for the same reason.
	label := gitLabel(args)
	if err := c.Run(); err != nil {
		if oerr := outW.Err(); oerr != nil {
			return "", fmt.Errorf("git %s: %w: %s", label, oerr, textbound.RedactHome(textbound.Snippet(errb.String())))
		}
		return "", fmt.Errorf("git %s: %w: %s", label, err, textbound.RedactHome(textbound.Snippet(errb.String())))
	}
	if oerr := outW.Err(); oerr != nil {
		return "", fmt.Errorf("git %s: %w", label, oerr)
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

// gitLabel is the shareable name for a git invocation: the subcommand
// only, skipping global "-C <dir>" / "-c <k=v>" pairs whose values are
// paths or config. "" when no subcommand is present.
func gitLabel(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-C" || a == "-c" {
			i++ // skip its value too
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return textbound.SingleLine(a)
	}
	return ""
}

// Top returns the root of the repo containing the working directory.
func Top() (string, error) { return TopCtx(context.Background()) }

// TopCtx is Top bounded by ctx.
func TopCtx(ctx context.Context) (string, error) { return GitCtx(ctx, "rev-parse", "--show-toplevel") }

var githubRemote = regexp.MustCompile(`^(?:https://|ssh://)?(?:git@)?github\.com[:/]([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// ParseGitHubRemote returns owner/name for a github.com remote URL.
func ParseGitHubRemote(url string) (string, bool) {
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
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(" ~^:?*[\\", r) {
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

// CheckCtx enforces what a remote run needs: a clean tree (grok pushes local changes to a cursor/* branch),
// a non-detached branch with no unpushed commits (the VM clones the remote) and a GitHub origin.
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
		return r, errors.New("uncommitted changes: commit or stash them first (grok cloud send would push them to a cursor/* branch, and the VM clones the remote)")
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
	repo, ok := ParseGitHubRemote(origin)
	if !ok {
		return r, errors.New("origin is not a GitHub repo")
	}
	r.Repo = repo
	return r, nil
}
