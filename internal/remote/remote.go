// Package remote holds the scripts a session runs on its machine and renders their variables.
package remote

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

//go:embed setup.sh
var setup []byte

//go:embed run.sh
var run []byte

//go:embed launch.sh
var launch []byte

// profiles holds the built-in script profiles, profile_NAME.EXT, each run through its shebang.
//
//go:embed profile_*.sh profile_*.py
var profiles embed.FS

// Setup is the setup.sh script run on the machine. Like Run and Launch it
// returns a copy, so no caller can mutate the shared embedded bytes.
func Setup() []byte { return append([]byte(nil), setup...) }

// Run is the run.sh script run on the machine for the gauntlet profile.
func Run() []byte { return append([]byte(nil), run...) }

// Launch is the launch.sh script that starts a script profile in tmux on the machine.
func Launch() []byte { return append([]byte(nil), launch...) }

// Profile names. gauntlet runs setup.sh and run.sh, shell runs nothing, custom runs the user's own
// file, and geekbench runs bench's script (ProfileScript) with --geekbench-only.
const (
	ProfileGauntlet  = "gauntlet"
	ProfileShell     = "shell"
	ProfileCustom    = "custom"
	ProfileGeekbench = "geekbench"
	// Profiles that own a script reading the env file: the launcher checks their contract before a
	// machine starts. Geekbench reads the same file through bench's script, and profileEnvs carries
	// its pair too.
	ProfileBench = "bench"
	ProfileK0s   = "k0s"
	ProfileNomad = "nomad"
)

// ProfileScript returns the built-in script for a script profile, false for any other name.
func ProfileScript(name string) ([]byte, bool) {
	if !KnownProfile(name) {
		return nil, false // also keeps glob metacharacters out of the pattern below
	}
	if name == ProfileGeekbench {
		name = "bench"
	}
	matches, err := fs.Glob(profiles, "profile_"+name+".*")
	if err != nil || len(matches) != 1 {
		return nil, false
	}
	b, err := profiles.ReadFile(matches[0])
	return b, err == nil
}

// profileNames is Profiles' list, built once at init: KnownProfile runs per loaded
// session (session.validate), and rebuilding the ReadDir plus sort on every call
// is work the embedded set never changes. Profiles clones it, so callers may
// still edit what they get.
var profileNames = func() []string {
	names := []string{ProfileGauntlet, ProfileShell, ProfileCustom, ProfileGeekbench}
	entries, _ := profiles.ReadDir(".") // embedded: cannot fail
	for _, e := range entries {
		base := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		names = append(names, strings.TrimPrefix(base, "profile_"))
	}
	slices.Sort(names)
	return names
}()

// Profiles lists every profile name, sorted; custom is selected only by a script path given to run.
func Profiles() []string { return slices.Clone(profileNames) }

// KnownProfile reports whether name is a profile a session may record; it reads profileNames, not
// Profiles, so there is no per-call copy. Gauntlet is the default: it is known, but a session
// records it as an empty Profile.
func KnownProfile(name string) bool { return slices.Contains(profileNames, name) }

// SessionDir holds one session's files on the machine: scripts, binaries, keys, log, exit status.
// It lives here, not in a backend: cloud and ssh backends share it.
const SessionDir = "~/.sortie/{id}"

// Vars is the per-session configuration the scripts source.
type Vars struct {
	ID, Dir, Repo, Branch, Workdir string
	GitName, GitEmail              string
	HaveKey, Keep, Cloud           bool
	Release                        string // release file a cloud VM's agent watches
	Ready                          string // file a cloud agent writes once dependencies are installed; empty: no wait
	ReadyWait                      int    // seconds run.sh waits for Ready before starting gauntlet anyway
	Image                          string // container image launch.sh runs the profile in; empty: on the machine
	Args                           []string
}

// Render returns Vars as bash assignments: strings are quoted and a leading ~/ becomes "$HOME"/,
// bools as 1 or an empty string, READY_WAIT as an integer, and Args as an array.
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
	line("IMAGE", Quote(v.Image))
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
