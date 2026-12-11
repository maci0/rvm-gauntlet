<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo-dark.svg">
    <img src="docs/logo-light.svg" alt="sortie" width="330">
  </picture>
</h1>

Sortie launches a machine on Grok, Antigravity, your own SSH server, or through an external provider. Use it for a shell, a [gauntlet](https://github.com/maci0/gauntlet) review, a k0s or Nomad worker, a benchmark, or a custom script.

```sh
sortie up --profile=shell             # a fresh VM, your terminal attached to it
sortie up -- review -r project        # gauntlet reviews this repo's branch on a VM
sortie up --profile=k0s --env-file=k0s.env --detach   # a k0s worker
sortie ls                             # what is running where
sortie rm                             # stop the run and release the machine
```

## Install

Install Sortie from `main`. Sessions created by the pre-rename launcher stay in its own store; finish or `rm` them with that launcher first.

```sh
go install github.com/maci0/sortie/cmd/sortie@main
sortie doctor
```

Sortie runs locally on Linux and macOS, amd64 and arm64, and provisions Linux x86_64 machines only. Windows is compile-only: the binary is cross-compiled and vetted in CI, `update` refuses there, and a new version needs another `go install`.

Every backend needs an SSH key: cloud VMs use an unencrypted `~/.ssh/id_ed25519` by default; the `ssh` and `provider` backends also accept ssh-agent keys. A `grok` launch and the gauntlet profile need a clean, pushed GitHub branch; the gauntlet profile also needs a GitHub token (`GH_TOKEN`, `GITHUB_TOKEN`, or a signed-in `gh`), microagent config at `~/.microagent/config.toml`, and `git config user.name` and `user.email` set. Override paths with `SORTIE_SSH_KEY`, `SSH_AUTH_SOCK`, and `MICROAGENT_CONFIG`.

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
sortie prune                         forget archived or cancelled Grok sessions, delete their deploy keys
sortie doctor [--backend=NAME] [--host=HOST] [--provider=NAME] [--profile=NAME]
                                     check local prerequisites for a backend and profile
sortie update [--check]              replace this binary with the latest checksum-verified release
sortie version|--version|-version    print the version
sortie schema [COMMAND]              print the capability document (clispec.dev, JSON)
sortie help [COMMAND]                show help for the whole CLI or one command
```

`up` flags (ARGS after `--` go to the profile):

```
--backend=NAME       agy, grok, provider, ssh (default: $SORTIE_BACKEND, else grok)
--host=[USER@]HOST[:PORT]
                     server for the ssh backend; its host key must be in ~/.ssh/known_hosts
--provider=NAME      external provider for the provider backend (default: $SORTIE_PROVIDER);
                     runs sortie-provider-<NAME> on PATH
--provider-opt=K=V   provider option passed to provision (repeatable, provider backend only)
--profile=NAME       what runs on the machine: bench, blender, gauntlet, geekbench, k0s, nomad, shell (default gauntlet)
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

With `-o json` before the command, data commands print one JSON document; a failure prints `{"error":{"kind":...,"message":...}}` as the last line of stderr. `sortie schema` describes every command, its arguments, output fields, error kinds and exit codes in the [clispec](https://clispec.dev) 0.3 format, without network or credentials.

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
| [`blender`](docs/blender/README.md) | renders an inclusive animation frame range to numbered PNGs | none |
| `geekbench` | Geekbench 6 CPU only, ending with one JSON result line | optional `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` together; unlicensed runs upload publicly |
| `bench` | the CPU, memory, disk and HTTPS benchmark from [VM benchmarks](docs/vm-benchmarks.md), ending with one JSON line | optional `GEEKBENCH=6`, plus `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` together; unlicensed Geekbench uploads its results publicly |

For distributed Blender rendering, install the same Blender version on each worker and mount the scene, its assets and a shared output directory at the same absolute paths. Assign each worker a disjoint positive frame range. For example, render frames 1–100 on two SSH hosts:

```sh
sortie up --backend=ssh --host=render-a --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 1 50
sortie up --backend=ssh --host=render-b --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 51 100
```

Run `sortie wait ID` for each session. Frames appear as `frame-000001.png` through `frame-000100.png` in the shared output directory. Use a separate directory per job.

Create a worker token on the controller with `k0s token create --role=worker`. Store it as `K0S_TOKEN=VALUE` in a local `k0s.env` file with mode 600. Optional labels and taints go in the same file.

```sh
sortie up --profile=k0s --env-file=k0s.env --detach
sortie logs
```

Script profiles run in tmux, logging to `run.log`, so `logs`, `wait` and `rm` work as for gauntlet; `k0s` and `nomad` install a pinned, SHA-256-checked binary first. `--profile-file=PATH` runs your own `#!` script the same way, and `--image=REF` runs the script inside `docker run --privileged --network host` on the machine. Join tokens go in the env file: it travels over SSH and never reaches the agent prompt or argv. Sortie checks a profile's required keys (`K0S_TOKEN`, `NOMAD_SERVERS`) and the Geekbench license pair before starting a machine, so those fail locally instead of after the VM is provisioned; `bench` and `geekbench` also need `python3` 3.9+ on the machine. Run one Sortie k0s worker per host. A worker needs a reachable control plane; [k0s over Tailscale on Grok VMs](docs/grok-tailscale-kubernetes.md) shows the networking.

## Backends

| Backend | Needs | Observed capacity |
| --- | --- | --- |
| `grok` | `grok login` | Ultra: at least 544 concurrent agents, 519 VMs verified over SSH, cap unknown. Earlier: 31 VMs on SuperGrok, 10 on Premium. [Measurements](docs/vm-benchmarks.md) |
| `agy` | Antigravity login and local tmux | 15 environments; the agent refuses the tailcat SSH setup |
| `ssh` | your server, its host key in `~/.ssh/known_hosts`; bash, git, tmux, curl, sha256sum or shasum | host-dependent |
| `provider` | `sortie-provider-<NAME>` on `PATH` returning a direct TCP SSH endpoint (`provision`/`status`/`release`) | provider-dependent |

On a cloud backend the agent starts [tailcat](https://github.com/tailscale/tailcat), an SSH server reached over WireGuard, and posts its address to a random ntfy topic; sortie connects there. The agent can end its turn early; `status`, `wait`, and interactive `ssh` or `attach` ask Grok to hold the VM again. Nothing polls a detached `shell` or worker session, so keep it awake from a host you control:

```sh
scripts/grok-keepalive.sh "$id"   # 10 minutes between checks by default
```

Set `SORTIE_KEEPALIVE_SECONDS` to change the interval. See [Keep Grok sessions active](docs/grok-tailscale-kubernetes.md#keep-grok-sessions-active) for a polling service. Reauthenticate with `grok login` if the session expires. To end a held Antigravity conversation, use `/resume` and F4.

When the profile exits, the VM is released unless `--keep` was set. On Grok, `rm` permanently deletes the agent conversation. If Sortie cannot inspect a VM over SSH, `rm` requires `--force`. Copy out any files you need before forcing removal.

## Status

Works: gauntlet runs on Grok and on your own SSH server, attach, logs, pull, rm, and self-update. Antigravity provisions VMs, but its agent refuses the SSH setup, so sortie cannot reach them.

The k0s lab verifies the network and worker setup separately. Live joins via the built-in k0s and Nomad profiles, cloud container mode, and Geekbench licensing remain unverified.

## Docs

[Roadmap](roadmap.md) · [Architecture](docs/architecture.md) · [Recovery](docs/recovery.md) · [Threat model](docs/THREAT_MODEL.md) · [VM benchmarks](docs/vm-benchmarks.md) · [k0s on Grok VMs](docs/grok-tailscale-kubernetes.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md) · [Provenance](docs/provenance.md)

Inspect an untrusted checkout with [sortie-git-safe.sh](scripts/sortie-git-safe.sh) instead of plain git.

## Developing

`make check` runs the full gate; it needs Go, shellcheck, git, and Python 3.10+. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

AGPL-3.0.
