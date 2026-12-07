// Package remote holds the scripts a session runs on its machine and renders their variables.
package remote

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed setup.sh
var setup []byte

//go:embed run.sh
var run []byte

// Setup is the setup.sh script run on the machine. A copy, so no caller can
// mutate the embedded bytes other uploaders share.
func Setup() []byte { return append([]byte(nil), setup...) }

// Run is the run.sh script run on the machine.
func Run() []byte { return append([]byte(nil), run...) }

// SessionDir holds one session's files on the machine: scripts, binaries, keys, log, exit status.
// It lives with the scripts it names, not with any one backend: cloud and ssh backends share it.
const SessionDir = "~/.rvm/{id}"

// Vars is the per-session configuration the scripts source.
type Vars struct {
	ID, Dir, Repo, Branch, Workdir string
	GitName, GitEmail              string
	HaveKey, Keep, Cloud           bool
	Release                        string // release file a cloud VM's agent watches
	Ready                          string // file a cloud agent writes once dependencies are installed; empty: no wait
	ReadyWait                      int    // seconds run.sh waits for Ready before starting gauntlet anyway
	Args                           []string
}

// Render returns Vars as bash assignments. Every value is quoted; a leading ~/ becomes "$HOME"/.
func (v Vars) Render() []byte {
	var b strings.Builder
	line := func(k, val string) { fmt.Fprintf(&b, "%s=%s\n", k, val) }
	line("ID", Quote(v.ID))
	line("D", Path(v.Dir))
	line("REPO", Quote(v.Repo))
	line("BRANCH", Quote(v.Branch))
	line("WORKDIR", Path(v.Workdir))
	line("GN", Quote(v.GitName))
	line("GE", Quote(v.GitEmail))
	line("HAVE_KEY", flag(v.HaveKey))
	line("KEEP", flag(v.Keep))
	line("CLOUD", flag(v.Cloud))
	line("RELEASE", Path(v.Release))
	line("READY", Path(v.Ready))
	line("READY_WAIT", fmt.Sprint(v.ReadyWait))
	q := make([]string, len(v.Args))
	for i, a := range v.Args {
		q[i] = Quote(a)
	}
	line("ARGS", "("+strings.Join(q, " ")+")")
	return []byte(b.String())
}

// flag renders a bool the way the scripts test it: non-empty is true.
func flag(on bool) string {
	if on {
		return "1"
	}
	return "''"
}

// Quote single-quotes s for bash.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Path quotes a remote path, keeping ~ and a leading ~/ expandable as "$HOME".
func Path(p string) string {
	if p == "~" {
		return `"$HOME"`
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return `"$HOME"/` + Quote(rest)
	}
	return Quote(p)
}
