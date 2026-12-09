# <img src="docs/logo.svg" alt="sortie" width="330">

sortie turns a disposable cloud VM (Grok, Antigravity) or your own SSH server into a machine you drive from your terminal, and runs a launch profile on it: a [gauntlet](https://github.com/maci0/gauntlet) review of your branch, a shell, a k0s or Nomad worker, a benchmark, or your own script.

## Why

Cloud coding agents come with a VM, but you only reach it through the agent's chat. sortie asks the agent to open an SSH server on that VM, then treats it like any SSH host: upload over SSH, run in tmux, attach, follow the log, wait for the exit code, release the VM when the profile ends. The same commands work on a server you own. A launch profile is the machine's cloud-init: what runs once it is up, with secrets uploaded over SSH instead of pasted into a prompt.

```sh
sortie up --profile=shell             # a fresh VM, your terminal attached to it
sortie up -- review -r project        # gauntlet reviews this repo's branch on a VM
sortie up --profile=k0s --env-file=k0s.env --detach   # a k0s worker
sortie ls                             # what is running where
sortie rm                             # stop the run and release the machine
```

## Install

Download the binary for your platform from the [latest release](https://github.com/maci0/sortie/releases/latest), check it against `checksums.txt`, and put it on your `PATH`. Releases cover Linux and macOS on amd64 and arm64. Or build it:

```sh
go install github.com/maci0/sortie/cmd/sortie@latest
sortie doctor          # checks the local prerequisites for the default backend
```

Every backend needs an SSH key: an unencrypted `~/.ssh/id_ed25519` for cloud VMs (its public half is derived from it), plus ssh-agent keys for the ssh backend. The gauntlet profile also needs a clean, pushed GitHub branch, a GitHub token (`GH_TOKEN`, `GITHUB_TOKEN`, or a signed-in `gh`), and microagent config at `~/.microagent/config.toml`. Override paths with `SORTIE_SSH_KEY`, `SSH_AUTH_SOCK`, and `MICROAGENT_CONFIG`.

## Usage

```
sortie up [flags] [-- ARGS...]       start a machine, run a profile, attach (see up --help)
sortie attach [ID]                   reattach to the run (detach: Ctrl-b d)
sortie logs [ID]                     follow the run log
sortie ssh [ID] [COMMAND...]         shell, or one command, on the machine
sortie status [ID]                   machine state and whether the profile still runs
sortie wait [--interval DUR] [ID]    block until the profile exits; exit with its status
sortie pull [ID]                     fetch a gauntlet run's commits and uncommitted work (sortie-ID/wip)
sortie ls|list                       list sessions, machine state and installed versions
sortie rm [--force] [ID | AGENT | --all]
                                     stop the run, release the machine, delete its deploy key
sortie doctor [--backend=NAME] [--host=HOST] [--profile=NAME]
                                     check local prerequisites for a backend and profile
sortie update [--check]              replace this binary with the latest checksum-verified release
sortie version|--version|-version    print the version
sortie schema [COMMAND]              print the capability document (clispec.dev, JSON)
sortie help [COMMAND]                show help for the whole CLI or one command
```

`up` flags (ARGS after `--` go to the profile):

```
--backend=NAME       agy, grok, ssh (default: $SORTIE_BACKEND, else grok)
--host=[USER@]HOST[:PORT]
                     server for the ssh backend; its host key must be in ~/.ssh/known_hosts
--profile=NAME       what runs on the machine: bench, gauntlet, k0s, nomad, shell (default gauntlet)
--profile-file=PATH  run your own script (needs a #! line), like cloud-init user data
--env-file=PATH      NAME=VALUE lines exported to a script profile; uploaded over SSH (mode 600)
--image=REF          run the script profile in this container image (privileged, host network)
--detach             start the run but do not attach
--keep               keep a cloud VM alive after the profile exits
--message=TEXT       extra instructions for a cloud agent (no secrets: it is part of the prompt)
-h, --help           show help
```

An ID defaults to the newest session for the current repo, or the only session outside a repo. Sessions live in `$XDG_STATE_HOME/sortie` (default `~/.local/state/sortie`), and `rm` keeps each run log as `logs/ID.log` there. Exit codes: 0 success, 1 error, 2 usage error, 3 update available (`update --check`), 130 interrupted; `wait` and `ssh` pass the remote exit code through.

### Scripting

Put `-o json` before the command and data commands print one JSON document; a failure prints `{"error":{"kind":...,"message":...}}` as the last line of stderr. `sortie schema` describes every command, its arguments, output fields, error kinds and exit codes in the [clispec](https://clispec.dev) 0.3 format, without network or credentials.

```sh
sortie -o json up --profile=shell --detach   # prints {"id":…,"backend":…,"profile":…}
sortie -o json ls | jq -r '.items[].id'
sortie schema status
```

## Profiles

| Profile | Runs | Env file |
| --- | --- | --- |
| `gauntlet` (default) | clones your branch and runs gauntlet with the ARGS | none |
| `shell` | nothing; reconnect with `sortie ssh ID` | none |
| `k0s` | k0s worker joining an existing controller | `K0S_TOKEN`; optional `NODE_IP`, `NODE_NAME`, `NODE_LABELS`, `NODE_TAINTS` |
| `nomad` | Nomad client joining existing servers (no TLS: use a private network) | `NOMAD_SERVERS`; optional `NOMAD_DATACENTER`, `NOMAD_NODE_CLASS`, `NOMAD_NETWORK_INTERFACE`, `NODE_NAME` |
| `bench` | the CPU, memory, disk and HTTPS benchmark from [VM benchmarks](docs/vm-benchmarks.md), ending with one JSON line | optional `GEEKBENCH=6`; unlicensed Geekbench uploads its results publicly |

```sh
cat > k0s.env <<'EOF'
K0S_TOKEN=<output of: k0s token create --role=worker>
NODE_LABELS=pool=grok
EOF
sortie up --profile=k0s --env-file=k0s.env --detach
sortie logs
```

Script profiles download a pinned, SHA-256-checked binary and run in tmux, logging to `run.log`, so `logs`, `wait` and `rm` work as for gauntlet. `--profile-file=PATH` runs your own `#!` script the same way, and `--image=REF` runs the script inside `docker run --privileged --network host` on the machine. Join tokens go in the env file: it travels over SSH and never reaches the agent prompt or argv. A worker only joins a control plane it can reach; [Kubernetes over Tailscale on Grok VMs](docs/grok-tailscale-kubernetes.md) shows the networking.

## Backends

| Backend | Needs | Observed capacity |
| --- | --- | --- |
| `grok` | `grok login` | 31 running VMs on SuperGrok, 10 on Premium |
| `agy` | Antigravity login and local tmux | 15 environments; the agent refuses the tailcat SSH setup |
| `ssh` | your server, its host key in `~/.ssh/known_hosts`; bash, git, tmux, curl, sha256sum | host-dependent |

On a cloud backend the agent starts [tailcat](https://github.com/tailscale/tailcat), an SSH server reached over WireGuard, and posts its address to a random ntfy topic; sortie connects there. The agent can end its turn early. `status`, `wait`, and `attach` ask Grok to resume it while a run is active. A detached `shell` or worker session has nothing polling it, so keep it awake from a host you control:

```sh
while :; do sortie status "$id"; sleep 30; done
```

For a long-lived worker, [Keep Grok sessions active](docs/grok-tailscale-kubernetes.md#keep-grok-sessions-active) has the polling script and a user service.

When the profile exits, the VM is released unless `--keep` was set. Copy files out of a cloud VM before `rm --force ID`.

## Status

Works: gauntlet runs on Grok and on your own SSH server, attach, logs, pull, rm, and self-update. Antigravity provisions VMs, but its agent refuses the SSH setup, so sortie cannot reach them.

Partial: the k0s, nomad and bench profiles, `--profile-file`, `--env-file` and `--image` pass their tests with stubbed tools, but none has joined a live cluster or run on a cloud VM yet. The Geekbench step and license unlock are untested.

## Docs

[Architecture](docs/architecture.md) · [Recovery](docs/recovery.md) · [Threat model](docs/THREAT_MODEL.md) · [VM benchmarks](docs/vm-benchmarks.md) · [Kubernetes on Grok VMs](docs/grok-tailscale-kubernetes.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md) · [Provenance](docs/provenance.md)

Inspect an untrusted checkout with [sortie-git-safe.sh](scripts/sortie-git-safe.sh) instead of plain git.

## Developing

`make check` runs the full gate; it needs Go, shellcheck, git, and Python 3.10+. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

AGPL-3.0.
