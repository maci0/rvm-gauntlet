// Command sortie borrows a remote machine (a Grok or Antigravity cloud VM, or an SSH server you
// own) and runs a launch profile on it for the current git repo.
package main

import (
	"os"

	"github.com/maci0/sortie/internal/cli"
)

// version is set at release build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() { os.Exit(cli.Main(version, os.Args[1:])) }
