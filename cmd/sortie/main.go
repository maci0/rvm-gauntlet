// Command sortie borrows a remote machine (a Grok or Antigravity cloud VM, a machine an external
// sortie-provider-<NAME> provisions, or an SSH server you own) and runs a launch profile on it for
// the current git repo.
package main

import (
	"os"
	"runtime/debug"
	"strings"

	"github.com/maci0/sortie/internal/cli"
)

// version is set at release build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() { os.Exit(cli.Main(buildVersion(version, moduleVersion()), os.Args[1:])) }

// moduleVersion is the module version `go install .../cmd/sortie@vX.Y.Z` (README
// Install) embeds: v0.14.0 for a release, a pseudo-version for @main, "" for a
// local build ("(devel)"). No -ldflags stamp is applied on that path.
func moduleVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi == nil || bi.Main.Version == "(devel)" {
		return ""
	}
	return bi.Main.Version
}

// buildVersion prefers the release stamp and falls back to the module version, so
// a `go install` binary reports what it is instead of "dev": sessions record it as
// their launcher, `sortie update` compares it with the latest tag, and a bug report
// names it. The leading v is dropped to match the asset and CHANGELOG form (0.14.0).
func buildVersion(stamped, module string) string {
	for _, v := range []string{stamped, module} {
		v = strings.TrimPrefix(v, "v")
		if v != "" && v != "dev" && v != "(devel)" {
			return v
		}
	}
	return "dev"
}
