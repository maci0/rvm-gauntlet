// Command rvm-gauntlet runs gauntlet for the current git repo on a remote machine: a Grok or
// Antigravity cloud VM, or an SSH server you own.
package main

import (
	"os"

	"github.com/maci0/rvm-gauntlet/internal/cli"
)

// version is set at release build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() { os.Exit(cli.Main(version, os.Args[1:])) }
