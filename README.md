# rvm-gauntlet

Borrow a disposable cloud VM (Grok, Antigravity) or use your own SSH server, then run a launch profile on it: a [gauntlet](https://github.com/maci0/gauntlet) review of the current GitHub checkout, a shell, a K3s, k0s or Nomad worker, or your own script. Your terminal stays attached over SSH.

```sh
rvm-gauntlet up --detach -- runs
rvm-gauntlet wait
rvm-gauntlet rm
```

## Install

Put a binary from the [latest release](https://github.com/maci0/rvm-gauntlet/releases/latest) on your `PATH` after verifying `checksums.txt`. Releases cover Linux and macOS on amd64 and arm64. The remote must be Linux x86_64.

```sh
go install github.com/maci0/rvm-gauntlet/cmd/rvm-gauntlet@vX.Y.Z
rvm-gauntlet doctor
```

Gauntlet runs need a clean, pushed GitHub branch, a GitHub token (`GH_TOKEN`, `GITHUB_TOKEN`, or signed-in `gh`), and microagent config at `~/.microagent/config.toml`. Cloud SSH uses an unencrypted private key at `~/.ssh/id_ed25519` and derives its public key. The SSH backend also accepts ssh-agent keys. Override paths with `MICROAGENT_CONFIG`, `RVM_SSH_KEY`, or `SSH_AUTH_SOCK`.

## Usage

```
rvm-gauntlet up [flags] [-- ARGS...]       start a machine, run a profile, attach
rvm-gauntlet attach [ID]                   reattach to the run (detach: Ctrl-b d)
rvm-gauntlet logs [ID]                     follow the run log
rvm-gauntlet ssh [ID] [COMMAND...]         shell, or one command, on the machine
rvm-gauntlet status [ID]                   machine state and whether the profile still runs
rvm-gauntlet wait [--interval DUR] [ID]    block until the profile exits; exit with its status
rvm-gauntlet pull [ID]                     fetch a gauntlet run's commits and uncommitted work (rvm-ID/wip)
rvm-gauntlet ls|list                       list sessions, machine state and installed versions
rvm-gauntlet rm [--force] [ID | --all]     stop the run, release the machine, delete its deploy key
rvm-gauntlet doctor [--backend=NAME] [--host=HOST]
                                           check local prerequisites for a backend
rvm-gauntlet update [--check]              replace this binary with the latest checksum-verified release
rvm-gauntlet version|--version|-version    print the version
rvm-gauntlet help [COMMAND]                show help for the whole CLI or one command

up flags (ARGS after -- go to the profile: gauntlet's flags, or a script profile's arguments):
--backend=NAME       grok, agy or ssh, case-insensitive (default: $RVM_BACKEND, else grok)
--host=[USER@]HOST[:PORT]   server for the ssh backend
--profile=NAME       gauntlet (default), shell, bench, k0s, k3s or nomad
--profile-file=PATH  run your own #! script instead of a built-in profile
--env-file=PATH      NAME=VALUE lines exported to a script profile, uploaded over SSH (mode 600)
--image=REF          run the script profile in this container image (privileged, host network)
--detach             start the run but do not attach
--keep               keep a cloud VM alive after the profile exits
--message=TEXT       extra instructions for a cloud agent (no secrets: it is part of the agent's prompt)
-h, --help           show help
```
Commands default to the newest session for the current repo, or the sole session outside a repo. Launch attachment, `attach`, and an interactive `ssh` require a terminal.

Sessions live under `$XDG_STATE_HOME/rvm-gauntlet` (default `~/.local/state/rvm-gauntlet`). `rm` saves logs under `logs/ID.log` there. Release downloads use `$XDG_CACHE_HOME/rvm-gauntlet` or the platform cache. Use absolute paths for path overrides. Exit codes are 0 for success, 1 for error, 2 for usage, and 130 for interruption. `wait` and `ssh` return remote exit codes.

## Profiles

A profile decides what runs once the machine is up on SSH, like cloud-init user data. `gauntlet` (the default) clones the branch and runs gauntlet. `shell` runs nothing; reconnect with `rvm-gauntlet ssh ID`. The script profiles download a pinned, SHA-256-verified binary and run it in tmux, logging to `run.log`; `logs`, `wait` and `rm` work as for gauntlet.

| Profile | Runs | Env file needs |
| --- | --- | --- |
| `k3s` | K3s agent joining an existing server | `K3S_URL`, `K3S_TOKEN` |
| `k0s` | k0s worker joining an existing controller | `K0S_TOKEN` |
| `nomad` | Nomad client joining existing servers | `NOMAD_SERVERS` |
| `bench` | the CPU, memory, disk and HTTPS benchmark from [VM benchmarks](docs/vm-benchmarks.md), printing one JSON line at the end; Geekbench 6 too with `GEEKBENCH=6` (unlicensed Geekbench uploads its results publicly) | nothing |

```sh
rvm-gauntlet up --profile=k3s --env-file=k3s.env --detach -- --node-label=pool=grok
```

Arguments after `--` go to the profile. Each script's header lists its optional variables. Join tokens belong in the env file: it travels over SSH and never reaches the agent prompt or a process's argv. `--profile-file=PATH` runs your own `#!` script the same way, and `--image=REF` runs the script inside that image with `docker run --privileged --network host` on the machine. The profiles only join a cluster the machine can already reach; see [Grok Kubernetes workers](docs/k3s-overlay.md) for the networking. Script and shell profiles skip gauntlet setup, microagent, and deploy keys. Grok still requires a clean, pushed GitHub branch.

For an existing host, add `--backend=ssh --host=USER@HOST`. No repo is needed. `rm ID` forgets that session. Copy out cloud VM files before releasing one with `rm --force ID`.

## Backends

| Backend | Requirements | Observed capacity |
| --- | --- | --- |
| `grok` | `grok login` | 31 running VMs on SuperGrok; 10 in an earlier Premium test |
| `agy` | Antigravity login and local tmux | 15 environments in an earlier test; managed-agent SSH setup was refused |
| `ssh` | Your server and its host key in `~/.ssh/known_hosts` | Host-dependent |

Grok operations use RPC after login. Reauthenticate with `grok login` if the saved session expires. Full SSH setup needs bash, git, tmux, curl and a SHA-256 tool. Zig projects also need jq and xz. See [VM sizes and benchmarks](docs/vm-benchmarks.md) and [Grok Kubernetes workers](docs/k3s-overlay.md).

## Run lifecycle

1. Validate the checkout and SSH credentials, verify the binaries, and try to create a GitHub deploy key. Without the key, a Grok VM's built-in GitHub token expires after an hour.
2. Connect over SSH. Cloud agents start [tailcat](https://github.com/tailscale/tailcat) and announce it over ntfy. Grok also tries a temporary startup terminal, with the agent prompt as fallback. Config and deploy keys travel over SSH.
3. Install and start gauntlet in tmux. Cloud runs wait up to 45 minutes for the dependency setup summary in `~/.rvm-ready`. Review runs default to `--sandbox-write ~/.cache` and a session log unless overridden.
4. Attach or reattach. When gauntlet exits, the VM is released unless `--keep` was set. `rm` removes the session and deploy key. Failed launches roll back; failed cleanup leaves the session available for retry.

A cloud agent can end its turn early. `status`, `wait`, and `attach` can ask Grok to resume while a run is active. For detached VM-only Grok sessions, [poll `status` from a separate host](docs/k3s-overlay.md#keep-grok-sessions-active). To end a held Antigravity conversation, use `/resume` and F4.

See [architecture](docs/architecture.md), [recovery](docs/recovery.md), and [provenance](docs/provenance.md) for details. Use [rvm-git-safe.sh](scripts/rvm-git-safe.sh) when inspecting an untrusted checkout interactively.

## Developing

Run `make check` with Go, shellcheck, git, and Python 3 installed. See [CONTRIBUTING.md](CONTRIBUTING.md), [CHANGELOG.md](CHANGELOG.md), and [SECURITY.md](SECURITY.md).

## License

AGPL-3.0.
