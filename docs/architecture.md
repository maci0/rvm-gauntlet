# Architecture

rvm-gauntlet is one Go binary. A backend only gets a machine onto SSH; everything after that (upload, setup, attach, logs, pull, rm) is the same SSH code for every backend.

```mermaid
flowchart LR
  cli[internal/cli<br/>commands] --> gitrepo[internal/gitrepo<br/>repo checks]
  cli --> github[internal/github<br/>releases, deploy keys]
  cli --> backend[internal/backend<br/>registry]
  cli --> vm[internal/vm<br/>SSH: tailcat or TCP]
  cli --> remote[internal/remote<br/>setup.sh, run.sh, vars]
  cli --> session[internal/session<br/>state files + KnownBackend]
  cli --> ntfy[internal/ntfy<br/>address report]
  cli --> textbound
  cli --> execctx[internal/execctx<br/>process-group exec]
  cli -.-> sshtest[internal/sshtest<br/>test SSH server]
  backend --> grok[grok.go<br/>grok cloud send, Connect RPC]
  backend --> agy[agy.go<br/>agy TUI in local tmux]
  backend --> ssh[ssh.go<br/>your server]
  backend --> session
  backend --> vm
  backend --> ntfy
  grok --> ntfy
  agy --> ntfy
  session --> gitrepo[internal/gitrepo<br/>repo checks]
  session --> ntfy[internal/ntfy<br/>address report]
  github --> textbound[internal/textbound<br/>display bounding + DisplayPath]
  github --> version[internal/version<br/>release-tag parse/order]
  cli --> version
  github --> execctx
  gitrepo --> execctx
  grok --> execctx
  session --> textbound
  session --> execctx
  vm --> textbound
  vm --> remote
  backend --> textbound
  classDef setup fill:#dbeafe,stroke:#3b82f6,color:#1e3a5f
  classDef optional fill:#f3e8ff,stroke:#9333ea,color:#581c87
  class cli,gitrepo,github,vm,remote,session,textbound,execctx setup
  class backend,grok,agy,ssh,ntfy optional
```

## Packages

| Package | Owns |
|---|---|
| `cmd/rvm-gauntlet` | `main`; the version string is set with `-ldflags "-X main.version=..."` |
| `internal/cli` | command dispatch, `--rvm-*` flag parsing, launch with rollback, every subcommand |
| `internal/backend` | the `Backend` interface and registry; `grok`, `agy`, `ssh`; the cloud agent prompt. Sits above `vm`/`session`/`ntfy` (it dials and waits for addresses), below `cli` |
| `internal/vm` | SSH client: dial over tailcat (cloud) or TCP with known_hosts (ssh), keepalive, uploads, PTY attach with reconnect. Takes a `Conn` projection (transport/ID/addr/user), never a session record, so it imports no `session` package |
| `internal/remote` | the embedded scripts that run on the machine and the per-session `vars` file |
| `internal/github` | REST calls: latest release, verified downloads, deploy keys |
| `internal/gitrepo` | local repo preconditions and GitHub remote parsing |
| `internal/ntfy` | waits for the VM's tailcat address on a random ntfy topic |
| `internal/session` | one JSON file per session in `$XDG_STATE_HOME/rvm-gauntlet` (`~/.local/state/rvm-gauntlet` when unset); `KnownBackend`, the one check both stored-file validation and `backend.Register` use. Branch/topic shapes delegate to `gitrepo.ValidBranch`/`ntfy.ValidTopic`; the Resolve restore fallback reads `git -C config` via `gitrepo.SafeConfigArgs`/`SanitizedEnv` |
| `internal/execctx` | `exec.CommandContext` with process-group cancellation on unix, plain on Windows; for local `git`/`gh`/`grok` calls that must not leave grandchildren holding the output pipes |
| `internal/retry` | exponential backoff; permanent errors |
| `internal/version` | release-tag parse/order (`Parse`/`Compare`/`CompareTags`); cli's three-component self-update rule and github's cache pruning both ride it, so a tag means the same in both layers |
| `internal/textbound` | rune-safe truncation of untrusted error bodies; shareable path/error rendering (`DisplayPath`, `RedactFSErr`), `HomeDir`, `SyncDir` (the durable-publish fsync shared by every writer layer), `HasControl` (the one control/invisible-format rule for shell-bound fields), `SanitizedGitEnv` (the one planted-`GIT_CONFIG_*` strip for git subprocesses), and `ReadCappedFile` (the one bounded file read) for every layer above it |
| `internal/sshtest` | in-process SSH server for tests |
| `internal/tools` | build-tagged `tools` only: pins `govulncheck` (`golang.org/x/vuln`) in go.mod so `make vuln` runs the go.sum-verified binary, never a floating fetch; never compiled into the shipped binary |

## Dependencies

Direct requires in `go.mod` (each justified — default is no new dependency; a bump needs the same "beats hand-writing it" reason recorded here):

| Module | Why this, not stdlib | Surface |
|---|---|---|
| `github.com/tailscale/tailcat` | WireGuard-tunnel SSH client (`NewClient`/`Addr`/`DialTCPPort` in `internal/vm`); no stdlib WireGuard. `ts_omit_*` tags (Makefile) compile out unused `tailscale.com` features. | compiled set, ~34 modules |
| `golang.org/x/crypto` | SSH client, handshake, known_hosts, agent (`internal/vm`, `internal/cli`), PQ-first exchange names; stdlib has no SSH client. | `ssh`, `ssh/agent`, `ssh/knownhosts` |
| `golang.org/x/term` | Terminal raw mode and size for attach (`internal/vm`, `internal/cli`); stdlib has no termios. | small |
| `golang.org/x/text` | Unicode NFC normalization at filesystem and identity boundaries (`unicode/norm` — home/path collapse, session `samePath`, grok/agy trust paths, deploy-key titles) and full case folding of backend names (`cases.Fold` in `foldBackendName`, `internal/cli`); hand-rolled NFC/folding is unsafe. | `unicode/norm`, `cases` (fold) |
| `golang.org/x/net` | IDNA/punycode for ssh host validation (`idna.Lookup` in `internal/backend/ssh.go`); hand-rolled IDNA is unsafe. | `idna` only |
| `golang.org/x/vuln` | Tool-only pinned `govulncheck` (see `internal/tools` above); nightly `make vuln`, not per-push. | not compiled |
| `golang.org/x/sys` | Windows-only directory sync (`windows.FlushFileBuffers` in `internal/textbound/syncdir_windows.go`); stdlib has no dir sync on Windows. Direct since `734b507` (the `14628d8` code importing it was indirect before). | `windows` only (windows/amd64) |

Supply-chain posture: every module exact-pinned in `go.mod`, hashes verified against `sum.golang.org` in committed `go.sum`; Makefile pins `GOPROXY`/`GOSUMDB`, empties `GOPRIVATE`/`GONOPROXY`/`GONOSUMDB`, re-derives `GOMODCACHE` (an ambient pre-seeded module cache is trusted without a `go.sum` re-hash), forces `-mod=readonly`/`GOWORK=off`. Dependabot bumps `gomod` and `github-actions` weekly (`.github/dependabot.yml`); workflows use full-SHA action pins — one exception: the SLSA provenance reusable workflow is tag-pinned `v2.1.0` (full SHA in the workflow comment; the generator self-verifies and fails on a SHA pin). Releases ship CycloneDX SBOM (`scripts/make-sbom.py` from `go list -deps` unioned over all release targets plus `go.sum` hashes; fails on unclassified license or missing hash) plus `THIRD-PARTY-LICENSES.txt` and `checksums.txt` covering all other assets (the binaries, the SBOM, `LICENSE`, and `THIRD-PARTY-LICENSES.txt`; `checksums.txt` itself is covered by the SLSA provenance subjects), a `sha256sum -c` verification of `checksums.txt` before publish, and SLSA provenance for every asset except the provenance file itself (subjects include `checksums.txt`); `update` verifies SHA-256 before replacing the binary and does not verify the provenance. Full module graph (`go list -m all`, ~670 modules) is mostly `tailscale.com` test/tooling deps (e.g. golangci-lint) and is not shipped — SBOM/license inventory is the compiled set only.

Known pins to watch: `tailscale.com` is pre-release (`v1.105.0-pre.…`) exactly as `tailcat v0.8.0` requires — bump only with tailcat, never independently. Remote tailcat binary download (`internal/backend/cloud.go`) is version- and SHA-256-pinned and verified on the VM before execution.

## Adding a backend

Write `internal/backend/NAME.go` with a type that implements `Backend` and an `init` that calls `Register("NAME", factory)`. The factory gets the `--rvm-*` options (today only `host`). First add `"NAME"` to session's known-backend list — the lower package session validates stored files against it, so `Register` panics on unlisted names.

- `Provision` must set `s.Transport`, `s.Addr` and `s.User`. Cloud backends also set `s.Topic` before launch (persisted via `Env.Persist`, cleared once the address arrives), so a mid-provision rerun resumes waiting on the topic the running agent posts to instead of minting a fresh one nobody posts to. Set `s.Agent` before anything can fail, so `Release` can clean up.
- `Cloud` returns true when the machine is disposable and its agent watches for `ReleaseFile` (`~/.rvm-release`, created by `run.sh` on exit unless `--rvm-keep`, or by `rm`'s wipe on a cloud VM); `provisionCloud` does the prompt and address wait for such backends.
- `Workdir` is the checkout path; `{id}` and `{repo}` are substituted. Use `remote.SessionDir + "/{repo}"` unless the provider checks the repo out itself.
- `Status` must not block for long; `status` and `ls` call it with a one-minute context (`probeTimeout`), but `provisionCloud` passes its own launch context. `rm` bounds its SSH probe with that timeout via `runState`/`Probe` and does not call `Status`.
- A backend may also implement `Resume(ctx, s) (bool, error)` (only `grok` does): it re-opens the turn of an agent that ended early. `status` calls it when the run is still going, `wait` on each poll that finds the run going, interactive `attach`/`ssh` every two minutes (`resumeWhile`), and `provisionCloud` once when a `Finished` agent ends before posting its address; each call reads `Status` once.
- Deterministic seams (tests/simulations; production defaults unchanged): `cli.App.Now` fixes session timestamps/ages (and, via `backend.Env.Now`, grok's trust `decided_at`; via `github.Client.WithNow`/`ntfy.Client.WithNow`/`backend.rpcNow`/`backend.rpcNowTime` (set by `backend.SetRPCNow` in `dispatch`), HTTP-date `Retry-After` waits and the no-arg grok `launch`/`trustGrokFolder` wrappers' `decided_at`; package-level `backend.lockNow`/`lockSleep` for the trust-lock deadline (mirrored from `App.Now`/`App.Sleep` by `backend.SetLockClock` in `dispatch`, like `SetRPCNow`)), `cli.App.Sleep`/`ntfy.Client.Sleep`/`retry` wait through injectable sleeps instead of real timers (launch wires `App.Sleep` into the ntfy client via `ntfy.Client.WithSleep`, into every `github.Client` via `WithSleep` — API, downloads and `downloadTo` — and, via `dispatch`, into the package-level `vm.DialSleep`/`backend.rpcSleep` (`backend.SetRPCSleep`) seams for SSH-dial (including `vm.Attach`'s 1s reconnect pause, via `attachWait`, and SSH keepalive cadence/reply bound in `VM.keepalive`), grok-RPC and trust-lock backoff no `App` value reaches; with `ntfy.Client.Sleep` injected, `WaitAddress`'s timeout is the sum of virtual waits, not a real `context.WithTimeout` deadline; `retry.Policy.Sleep` is the per-operation seam those ride on, package-level `retry.sleep` remains the test-only process seam), `cli.App.TopicReader`/`backend.Env.TopicReader` seeds the ntfy topic entropy and `cli.App.KeyReader` seeds deploy-key entropy (all nil = crypto/rand; topics/keys are security secrets in production), and `session.Store.List` tie-breaks equal `Created` on ID. `textbound.PruneStaleTempsAt` takes the sweep instant explicitly (cli live paths and grok trust repair pass the injected clock; `PruneStaleTemps` keeps the wall-clock default for callers with no clock in scope). Transient scratch suffixes (`wip-index-*`, upload temps) stay on `crypto/rand`: they exist only for concurrent-call uniqueness, never persist, and seeding them through the topic/key streams would couple unrelated draws. Security-sensitive randomness stays on `crypto/rand` and is never seeded in production wiring (`Main` never sets these). This is a thin CLI orchestrator over SSH/GitHub/cloud APIs — no single-seed whole-run replay exists; the seams make the persisted/local decisions around each step reproducible, not the remote/network effects.

## Launch

```mermaid
flowchart TD
  A[check repo, flags, keys, config] --> B[download and verify releases]
  B --> C[save session]
  C --> D[add deploy key]
  D --> E[backend.Provision]
  E --> F[dial SSH]
  F --> G[upload to ~/.rvm/ID]
  G --> H[setup.sh: clone, Zig, start tmux]
  H --> I[attach]
  C -. failure or Ctrl-C .-> R[rollback: wipe, Release, delete key, forget session]
  D -.-> R
  E -.-> R
  F -.-> R
  G -.-> R
  H -.-> R
  classDef setup fill:#dbeafe,stroke:#3b82f6,color:#1e3a5f
  classDef migration fill:#fef9c3,stroke:#eab308,color:#713f12
  classDef success fill:#bbf7d0,stroke:#16a34a,color:#14532d
  classDef danger fill:#fee2e2,stroke:#ef4444,color:#7f1d1d
  class A,B,C setup
  class D,E,F,G,H migration
  class I success
  class R danger
```

## On the machine

`~/.rvm/ID/` holds `vars`, `setup.sh`, `run.sh`, `bin/{gauntlet,microagent}` (plus a `zig` symlink for Zig projects), `microagent.toml` (mode 600, passed as `MICROAGENT_CONFIG`), `deploy_key` (only when one was created) and `known_hosts` (github.com pinned), `gauntlet.log` and, once gauntlet ends, `exit-code`. The checkout uses the deploy key through `core.sshCommand` under host alias `rvm-github`, which no cloud VM URL rewrite matches, and sets `commit.gpgsign` and `tag.gpgsign` to false, overriding the cloud VM's global signing with the provider's key. `rm` deletes the directory after saving the log and checking for unpushed work.

Remote commands run through the user's login shell, which may be zsh: quote anything zsh expands, such as a tmux target starting with `=`.

## Cloud agents

On Grok, `bootTailcat` (`internal/backend/grokenv.go`) first adds the same tailcat script as the `rvm-gauntlet-tailcat` terminal to the repo's personal environment (`SetPersonalEnvironmentJson`). Grok runs environment terminals at boot only when the environment has a `start` command, so `true # rvm-gauntlet` is added when there is none. Grok types a terminal's command into a shell after one round of expansion, so the command is the script base64-encoded and piped to `bash`. Grok also acknowledges, then skips, a write whose text matches an earlier version of the environment (`{}` included), so every write ends with a whitespace line encoding the time and is read back by JSON value (`sameJSON`, `internal/backend/grokenv.go` — the server may reformat its stored copy, so a byte compare would report a taken write as lost; an already-equal resend is skipped). The environment is restored (boot terminal and added `start` removed, `terminals` written as `[]`) once the address arrives or the launch fails. A launch skips this while another launch for the same repo is still waiting for its address (`cli.soleLaunch`), since the environment is per repo. An flock in the script makes the boot run and the agent's step 1 converge on one server. A crash between write and restore leaves the terminal in place until the next launch for that repo removes it.

The prompt asks the agent to download tailcat (pinned version and SHA-256), serve SSH for your public key only, post `tailcat=<address>` to the ntfy topic (8 tries with increasing waits, since providers share rate-limited egress IPs), and then loop on `sleep N; test -e ~/.rvm-release`. The server runs from a key saved with `genkey --fixed-region` under a shell loop that restarts it, so a crashed server comes back on the same address. Before holding, the agent installs the repository's build and test dependencies, carries out `--rvm-message` (prompt text, validated by `backend.ValidateMessage`), and writes a summary to `~/.rvm-ready`; `run.sh` waits for that file (at most `backend.ReadyWait`, 45 min) and sources `~/.profile` before starting gauntlet. The agent loops, re-running immediately when a sleep returns or times out. N is 3500 s on Grok and 540 s on Antigravity; Grok moves a foreground command to the background after ~54 min, which is safe because the agent re-runs the release check at once. The tailcat address is the server's WireGuard key, so the SSH host key is not checked again.
