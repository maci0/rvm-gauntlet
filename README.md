# rvm-gauntlet

Run [gauntlet](https://github.com/maci0/gauntlet) for the git repo you are in on a remote machine (a Grok or Antigravity cloud VM, or an SSH server you own), attached to your terminal like a local run. Same flags as `gauntlet`; the remote machine does the work.

```console
$ cd ~/Projects/openholiday
$ rvm-gauntlet --rvm-backend=ssh --rvm-host=localhost --rvm-detach runs
==> fetching latest gauntlet and microagent releases
==> starting a ssh machine for maci0/openholiday@main (session 20261207-155553)
==> connecting and installing gauntlet v1.52.1, microagent v0.34.1
==> preparing the checkout at ~/.rvm/20261207-155553/openholiday
==> gauntlet running in session 20261207-155553 (detach: Ctrl-b d, reattach: rvm-gauntlet attach, stop: rvm-gauntlet rm)
$ rvm-gauntlet wait
==> gauntlet in session 20261207-155553 exited with 1
$ rvm-gauntlet rm
==> removed 20261207-155553
```

## Why

A long gauntlet run ties up a laptop for hours. Cloud coding agents (Grok Build, Antigravity) come with a VM that idles while the agent waits on a command, so rvm-gauntlet asks the agent only to start an SSH server and keep its turn open. gauntlet, microagent and the git pushes then run beside it over SSH. Holding a Grok VM costs one tiny agent step per ~58 minutes, an Antigravity VM one per 9 minutes. A server you own works the same way without the agent.

## Install

```sh
# Pin an exact release version (never @latest: it floats with whatever the
# newest tag is, and `go install pkg@version` builds outside go.mod so it
# ignores this module's toolchain/lockfile pins — the release binary below
# is the reproducible artifact).
go install github.com/maci0/rvm-gauntlet/cmd/rvm-gauntlet@vX.Y.Z
```

Or download `rvm-gauntlet_<version>_<os>_<arch>` from the [latest release](https://github.com/maci0/rvm-gauntlet/releases/latest), check it against `checksums.txt` (which lists the binaries, the SBOM `rvm-gauntlet_<version>.cdx.json`, `LICENSE`, and `THIRD-PARTY-LICENSES.txt`; `checksums.txt` itself is covered only by the SLSA provenance subjects), and put it on your `PATH`. `rvm-gauntlet update` replaces the binary with the latest checksum-verified release later on.

Supported local platforms: Linux and macOS on amd64/arm64 (releases ship `linux_amd64`, `linux_arm64`, `darwin_amd64`, `darwin_arm64`; CI runs `make check` on `ubuntu-24.04` and `macos-15` and cross-vets the release matrix plus windows/amd64 compilation). Windows is not a released or tested local platform — the `update` command and local `tmux`/`agy` paths assume a POSIX host — even though the tree compiles for `windows/amd64`. The remote machine must be Linux x86_64: gauntlet and microagent binaries are `linux_amd64`, and `setup.sh` refuses other architectures instead of silently fetching an x86_64 toolchain for an arm64 host.

Versions follow Semantic Versioning; while the project is 0.x, breaking changes may land in a minor release and are flagged under "Breaking" in [CHANGELOG.md](CHANGELOG.md), which is the single record of what each release changed — releases are cut from it, so a tag without a matching section cannot publish. Only the latest 0.x line is maintained; older releases get fixes only by being superseded (see [SECURITY.md](SECURITY.md)).

You need git, a GitHub token (`GH_TOKEN`/`GITHUB_TOKEN`, or a signed-in `gh`), an unencrypted SSH key at `~/.ssh/id_ed25519` (`RVM_SSH_KEY` overrides; cloud backends accept only this file key — its public half is derived from it, no sibling `.pub` needed — while the `ssh` backend also offers ssh-agent keys via `SSH_AUTH_SOCK`), and a microagent config at `~/.microagent/config.toml` (`MICROAGENT_CONFIG` overrides). `rvm-gauntlet doctor` checks all of it for a backend. `TERM` is sent to the machine (default `xterm-256color` when unset).

## Usage

```
rvm-gauntlet [rvm flags] [gauntlet flags...]   start a machine, run gauntlet there, attach
rvm-gauntlet attach [ID]                       reattach to the run (detach: Ctrl-b d)
rvm-gauntlet logs [ID]                         follow the gauntlet log
rvm-gauntlet ssh [ID] [COMMAND...]             shell, or one command, in the checkout
rvm-gauntlet status [ID]                       machine state and whether gauntlet still runs
rvm-gauntlet wait [--interval DUR] [ID]        block until gauntlet exits; exit with its status
rvm-gauntlet pull [ID]                         fetch the run's commits and uncommitted work (rvm-ID/wip)
rvm-gauntlet ls|list                           list sessions, machine state and installed versions
rvm-gauntlet rm [--force] [ID | --all]         stop the run, release the machine, delete its deploy key
rvm-gauntlet doctor [rvm flags]                check local prerequisites for a backend
rvm-gauntlet update|upgrade [--check]          replace this binary with the latest checksum-verified release
rvm-gauntlet version|--version|-version        print the version
rvm-gauntlet help [COMMAND]                    show help for the whole CLI or one command

--rvm-backend=NAME   grok, agy or ssh, case-insensitive (default: $RVM_BACKEND, else grok)
--rvm-host=[USER@]HOST[:PORT]   server for the ssh backend
--rvm-detach         start the run but do not attach
--rvm-no-gauntlet    open a shell without running gauntlet (Grok still needs a repo)
--rvm-keep           keep a cloud VM alive after gauntlet exits
--rvm-message=TEXT   extra instructions for a cloud agent (no secrets: the provider CLI gets it as an argument)
--rvm-help           show help
```

Every other flag goes to gauntlet unchanged, and everything after a `--` goes to gauntlet as given. ID defaults to the newest session for the current repo; outside a repo, to the only session if there is just one. Sessions are JSON files in `$XDG_STATE_HOME/rvm-gauntlet/` (`~/.local/state/rvm-gauntlet/` when `XDG_STATE_HOME` is unset; a relative `XDG_STATE_HOME` is an error for store-backed commands and a `doctor` FAIL); `rm` saves the run log to `logs/ID.log` there (fsynced before the machine is wiped). Release downloads cache under `$XDG_CACHE_HOME/rvm-gauntlet/` (via `os.UserCacheDir` otherwise: `~/.cache/rvm-gauntlet/` on Linux, `~/Library/Caches/rvm-gauntlet/` on macOS, `$LocalAppData/rvm-gauntlet/` on Windows when `XDG_CACHE_HOME` is blank — a relative `LocalAppData` is ignored there; a relative `XDG_CACHE_HOME` is an error). Relative `RVM_SSH_KEY`/`MICROAGENT_CONFIG`/`SSH_AUTH_SOCK` values are errors (absolute paths only). Path env values (`RVM_SSH_KEY`, `SSH_AUTH_SOCK`, `MICROAGENT_CONFIG`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`) are trimmed of surrounding ASCII whitespace only — a leading Unicode space stays part of the path; backend, token envs and `--rvm-*` values trim surrounding Unicode whitespace and invisible format runes at the edges (a BOM prefix is dropped too). A blank value counts as unset except for `--rvm-backend=`/`--rvm-host=`, which is an error. Backend names are case-insensitive (`SSH`, `Grok` work). Before a launch downloads or starts anything, it validates the SSH credential the chosen backend will actually use — for a cloud backend an unencrypted key file (its public half is derived from the private key, so a missing, stale or mismatched sibling `.pub` cannot strand the run; `doctor` warns when one disagrees), for `ssh` that key or an answering ssh-agent — the same checks `doctor` reports.

Exit status: 0 success, 1 an error (message on stderr; `doctor` uses it for a failed check; `update --check` also exits 1 when a newer release is available), 2 a usage error (a bad flag or argument, before anything ran), 130 interrupted (Ctrl-C or SIGTERM). Any other code comes only from `wait` or `ssh`, mirroring the remote exit status. Data goes to stdout, progress and errors to stderr (an empty `ls` prints "no sessions" on stdout); `attach`, an interactive `ssh` shell, and a launch without `--rvm-detach` need a terminal and refuse without one.

## General-purpose VM

Run `rvm-gauntlet --rvm-no-gauntlet` to start a cloud VM and open a login shell. Add `--rvm-detach` to start in the background, then use `rvm-gauntlet ssh ID` with the printed session ID. This mode skips Gauntlet, microagent, repository dependency setup, and deploy keys. Grok still requires a clean GitHub checkout with a pushed branch because it provisions the VM from that repository.

With `--rvm-backend=ssh --rvm-host=USER@HOST`, the flag opens a shell on an existing server and requires no repository. Use `rvm-gauntlet rm ID` to forget that SSH session. For a cloud VM, copy out any files you want to keep, then use `rvm-gauntlet rm --force ID` to release it.

## Backends

| Backend | Machine | Needs | Limits |
|---|---|---|---|
| `grok` | Grok Build cloud VM: 4 vCPU, 16 GB, repo at `/workspace` | `grok` CLI, signed in | 10 running agents on Premium; the 11th is refused |
| `agy` | Antigravity remote environment: 2 CPU, repo cloned to `~/.rvm/ID/` | `agy` CLI, signed in; `tmux` | 15 running environments; as of 2026-12-07 its agent declines to start the SSH server, so runs do not start |
| `ssh` | any Linux x86_64 server you own; repo cloned to `~/.rvm/ID/` | `--rvm-host`, its host key in `~/.ssh/known_hosts`, and bash, git, tmux, curl and a SHA-256 tool (`sha256sum`, or BSD `shasum -a 256` where coreutils is absent) on it (plus `jq` and `xz` for Zig projects) | machine must run linux/amd64 gauntlet/microagent assets (an arm64 or macOS remote cannot run them; `setup.sh` refuses non-`Linux x86_64` hosts) |

A backend is one file in `internal/backend/` that registers itself; see [docs/architecture.md](docs/architecture.md).

## How a run works

1. Checks the repo (clean tree, branch pushed, GitHub origin) and fetches the latest gauntlet and microagent releases, checksum-verified and cached under the cache dir (see Usage). Nothing has started yet, so a mistake costs nothing.
2. Tries to add a fresh write deploy key for this session to the GitHub repo (when the token lacks admin rights it warns and continues without one). A Grok VM's own GitHub token expires an hour after boot.
3. Gets a machine. A cloud backend starts an agent whose prompt starts a key-only [tailcat](https://github.com/tailscale/tailcat) SSH server and posts its address to a random [ntfy.sh](https://ntfy.sh) topic. On Grok the same script also runs at VM boot, before the agent acts: rvm-gauntlet adds it as a terminal to the repo's personal Grok environment for the launch and restores the environment once the address is in; rvm-gauntlet then renames a Grok agent to `gauntlet OWNER/REPO@BRANCH (ID)`. The agent then installs what the repo needs to build and test (system packages, pinned toolchains, dependencies, worked out from the README, build files and CI), carries out your `--rvm-message` if you gave one, writes a summary to `~/.rvm-ready`, and keeps the turn open. The ssh backend just connects.
4. Over SSH, uploads into `~/.rvm/ID/`: the binaries, your microagent config, the deploy key (if one was created), your git name and email, and two scripts. Setup clones or updates the repo, installs the Zig version `build.zig.zon` asks for, and starts `gauntlet <your flags>` in tmux session `rvm-ID`. On a cloud VM the tmux session first waits up to 45 minutes for `~/.rvm-ready`, shows the agent's summary, and loads `~/.profile` so the installed tools are on `PATH`. For a review run (no subcommand, or `review`) it adds `--sandbox-write ~/.cache --log ~/.rvm/ID/gauntlet.log` unless you already pass `--no-sandbox` or `--log`; subcommands get neither flag.
5. Attaches, reconnecting while the network drops.
6. When gauntlet exits, its status goes to `~/.rvm/ID/exit-code`. A cloud VM is released (the agent ends its turn at its next check) unless `--rvm-keep` was given.

If any step fails, or you press Ctrl-C during the launch, everything already done is undone (on an SSH server, including wiping `~/.rvm/ID/`): the agent is stopped, the deploy key deleted, the session forgotten. If cleanup itself fails, the session is kept so `rvm-gauntlet rm` can retry.

Secrets travel only over SSH, never through an agent's prompt. Nothing outside `~/.rvm/ID/` is written on an SSH server, apart from the Zig install in `~/.rvm/zig/` and `~/.cache/` (created for `--sandbox-write` and the Zig cache), so inspecting a crafted checkout through the tool is safe; your own interactive `git` in that checkout is not covered by the tool, so use `scripts/rvm-git-safe.sh` (the same prefix plus per-driver pins for drivers the repo config names) instead of plain `git` there.

## Status

Verified 2026-12-07 with the ssh backend against localhost (launch, detach, `status`, `wait`, `ssh`, `pull`, `rm` refusing unpushed work, `rm --force`, attach and Ctrl-b d through a pty, deploy key cleanup) and with the grok backend (launch, `wait`, `status`, `rm`). A real `--once -r doc-review` run went through the ssh backend, and its pulled fixes are in this repo. The agy backend does not work as of 2026-12-07: with environments free, Antigravity's agent declined the setup twice ("I can't start an SSH server or reverse tunnel (such as `tailcat`) to expose this VM for external remote access"), the second time with the purpose stated plainly. The launch times out after 10 minutes and rolls back. `make check` runs gofmt, vet, `go fix -diff`, shellcheck (remote scripts and workflow `run:` blocks), a Python compile check over `scripts/*.py`, the unit tests (including run.sh executed with a stub gauntlet), the SBOM LF test, the Makefile-pins test and the changelog self-check; the race-detector suite runs nightly in CI and at release time (`make race`).

Limits:

- Only microagent is installed on the machine; `-a claude` and other agents fail there.
- Without admin rights on the repo there is no deploy key. Grok pushes then stop an hour after boot, and other machines can clone only public repos.
- Grok sessions use the Connect RPC the grok CLI itself ships (`GetBackgroundComposerInfo`, `RenameBackgroundComposer`, `AddAsyncFollowupBackgroundComposer`, `ArchiveBackgroundComposer`, `GetPersonalEnvironmentJson`, `SetPersonalEnvironmentJson`). It is undocumented and may change. An archived VM usually stops 6 to 11 minutes later; some ran 40+ minutes.
- A deploy key stays on GitHub until `rm`; `ls` marks sessions that still have one.
- A Grok agent can end its turn early (`ls` shows `finished`); Grok then recycles the VM and the run with it. While the run goes on, `status`, `wait` and `attach` ask the agent to resume holding the VM. Nothing does that for a detached run nobody checks on.
- Closing the local agy CLI does not end a remote agy turn. A cloud agent ends its turn when `rm` writes its release file, or by itself 20 minutes after start if rvm-gauntlet never connected. A conversation held otherwise needs deleting in agy: `/resume`, select it, F4.

## Developing

Go (version in `go.mod`), `shellcheck`, `git` and `python3` on PATH (`make check` names any missing one). `make help` lists targets; `make check` is the full CI gate and `make test-one PKG=./internal/ntfy RUN=TestWaitAddress` runs one test. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

AGPL-3.0, like gauntlet and microagent.
