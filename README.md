<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="sortie" width="330">
  </picture>
</h1>

Sortie launches a machine on Grok, Antigravity, your own SSH server, or through an external provider. Use it for a shell, a [gauntlet](https://github.com/maci0/gauntlet) review, a k0s or Nomad worker, a benchmark, or a custom script.

```sh
sortie run shell                      # a fresh VM, your terminal attached to it
sortie run gauntlet review -r project # gauntlet reviews this repo's branch on a VM
sortie run -d -e K0S_TOKEN k0s        # a k0s worker, its join token from your environment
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
sortie run [OPTIONS] PROFILE [ARGS...]
                                     start a machine, run a profile, attach (see run --help)
sortie attach [ID]                   reattach to the run (detach: Ctrl-b d)
sortie logs [ID]                     follow the run log
sortie ssh [ID] [COMMAND...]         shell, or one command, on the machine
sortie exec [ID] [--] COMMAND...      run one command on the machine, exit with its status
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

`run` options (before PROFILE; ARGS after PROFILE go to the profile verbatim):

```
PROFILE              bench, blender, gauntlet, geekbench, k0s, nomad, shell;
                     shell opens a shell, the rest run a script. Or a path containing / to
                     your own script (needs a #! line), like cloud-init user data
--backend=NAME       agy, grok, provider, ssh (default: $SORTIE_BACKEND, else grok)
--host=[USER@]HOST[:PORT]
                     server for the ssh backend; its host key must be in ~/.ssh/known_hosts
--provider=NAME      external provider for the provider backend (default: $SORTIE_PROVIDER);
                     runs sortie-provider-<NAME> on PATH
--provider-opt=K=V   provider option passed to provision (repeatable, provider backend only)
--env-file=PATH      NAME=VALUE lines exported to gauntlet or a script profile; uploaded over SSH (mode 600)
-e, --env=NAME       add NAME with its value from sortie's environment to the env file
                     (repeatable; wins over an --env-file line); NAME=VALUE is refused
--image=REF          run the script profile in this container image (privileged, host network)
-d, --detach         start the run but do not attach
--keep               keep a cloud VM alive after the profile exits
--message=TEXT       extra instructions for a cloud agent (no secrets: it is part of the prompt)
--rendezvous=NAME    how a cloud VM reports its address: ntfy (default), gitref or tailnet; see [rendezvous providers](docs/rendezvous/README.md)
-h, --help           show help
```

An ID defaults to the newest session for the current repo, or the only session outside a repo. Sessions live in `$XDG_STATE_HOME/sortie` (default `~/.local/state/sortie`), and `rm` keeps each run log as `logs/ID.log` there. Exit codes: 0 success, 1 error, 2 usage error, 3 update available (`update --check`), 130 interrupted; `wait` and `ssh` pass the remote exit code through.

### Scripting

With `-o json` before the command, data commands print one JSON document; a failure prints `{"error":{"kind":...,"message":...}}` as the last line of stderr. `sortie schema` describes every command, its arguments, output fields, error kinds and exit codes in the [clispec](https://clispec.dev) 0.3 format, without network or credentials.

```sh
sortie -o json run -d shell   # prints {"id":…,"backend":…,"profile":…}
sortie -o json ls | jq -r '.items[].id'
sortie schema status
```

## Profiles

| Profile | Runs | Env file |
| --- | --- | --- |
| [`gauntlet`](docs/profiles/gauntlet.md) | clones your branch and runs gauntlet with the ARGS | none |
| [`shell`](docs/profiles/shell.md) | nothing; reconnect with `sortie ssh ID` | none |
| [`k0s`](docs/profiles/k0s.md) | k0s worker joining an existing controller | `K0S_TOKEN`; optional `NODE_IP`, `NODE_NAME`, `NODE_LABELS`, `NODE_TAINTS` |
| [`nomad`](docs/profiles/nomad.md) | Nomad client joining existing servers (no TLS: use a private network) | `NOMAD_SERVERS`; optional `NOMAD_DATACENTER`, `NOMAD_NODE_CLASS`, `NOMAD_NETWORK_INTERFACE`, `NODE_NAME` |
| [`ghrunner`](docs/profiles/ghrunner.md) | a GitHub Actions runner (ephemeral by default) in a rootless Podman container, as an unprivileged user | `GH_RUNNER_URL`, `GH_RUNNER_TOKEN` (registration token); optional `GH_RUNNER_LABELS`, `GH_RUNNER_EPHEMERAL=0` |
| [`blender`](docs/profiles/blender.md) | renders an inclusive animation frame range to numbered PNGs | none |
| [`geekbench`](docs/profiles/geekbench.md) | Geekbench 6 CPU only, ending with one JSON result line | optional `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` together; unlicensed runs upload publicly |
| [`bench`](docs/profiles/bench.md) | the CPU, memory, disk and HTTPS benchmark from [VM benchmarks](docs/labs/vm-benchmarks.md), ending with one JSON line | optional `GEEKBENCH=6`, plus `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` together; unlicensed Geekbench uploads its results publicly |
| [Custom script](docs/profiles/custom.md) | uploads and executes a local script given as PROFILE, a path containing `/` | optional `NAME=VALUE` pairs |

Script profiles run in tmux. Use `sortie logs ID` for output and `sortie wait ID` for the exit status. Sortie uploads the env file (`--env-file` lines plus each `-e NAME` from your environment) over SSH and checks required keys before provisioning. With `--image=REF`, Docker runs the script in privileged mode with host networking.

## Backends

| Backend | Needs | Observed capacity |
| --- | --- | --- |
| [`grok`](docs/backend/grok.md) | `grok login` | Ultra: at least 544 concurrent agents, 519 VMs verified over SSH, cap unknown. Earlier: 31 VMs on SuperGrok, 10 on Premium. [Measurements](docs/labs/vm-benchmarks.md) |
| [`agy`](docs/backend/agy.md) | Antigravity login and local tmux | 15 environments; the agent refuses the tailcat SSH setup |
| [`ssh`](docs/backend/ssh.md) | your server, its host key in `~/.ssh/known_hosts`; bash, git, tmux, curl, sha256sum or shasum | host-dependent |
| [`provider`](docs/backend/provider.md) | `sortie-provider-<NAME>` on `PATH` returning a direct TCP SSH endpoint (`provision`/`status`/`release`) | provider-dependent |

A cloud profile releases its VM on exit unless launched with `--keep`. Copy out needed files before forced removal. [Grok keepalive and conversation deletion](docs/backend/grok.md) · [Antigravity session cleanup](docs/backend/agy.md)

## Status

Verified: Gauntlet on Grok and your own SSH server, plus attach, logs, pull, rm and self-update. Antigravity provisions VMs, but its agent refuses SSH setup, leaving them unreachable by Sortie.

The k0s lab verifies the network and worker setup separately. Live joins via the built-in k0s and Nomad profiles, cloud container mode, and Geekbench licensing remain unverified.

## Docs

[Documentation index](docs/README.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)

Inspect an untrusted checkout with [sortie-git-safe.sh](scripts/sortie-git-safe.sh) instead of plain git.

## Developing

`make check` runs the full gate; it needs Go, shellcheck, git, and Python 3.10+. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

AGPL-3.0.
