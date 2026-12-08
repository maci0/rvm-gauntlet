# Security

rvm-gauntlet is a single-user CLI: it runs gauntlet for a local git repo on
a remote machine (Grok/Antigravity cloud VM, or an SSH server you own),
uploading binaries and secrets to that machine over SSH. The full attack
surface, trust boundaries, and risk ranking are in
[docs/THREAT_MODEL.md](docs/THREAT_MODEL.md).

What the code actually does, so expectations match reality:

- SSH to your own server is verified against `~/.ssh/known_hosts`, as with
  `ssh` itself, and that backend offers your key file plus ssh-agent keys
  (`internal/vm/vm.go` `knownHosts`, `auth`). SSH to a cloud VM is
  authenticated by the tailcat (WireGuard) address posted to a random
  ntfy.sh topic; the SSH host key is not separately checked on that path,
  because the address itself is the server's key (`internal/vm/vm.go`
  `dialTailcat`). On that cloud path only the key file's signer is offered
  — no ssh-agent keys (`internal/vm/vm.go` `authFor`, `fileKeySigner`).
  The split is enforced, not merely routed: session loading rejects a
  backend/transport pair the backend never provisions (`ssh` only with
  TCP, cloud backends only with tailcat), and `authFor` errors on an
  unknown transport instead of falling through to agent keys
  (`internal/session/session.go` `validTransportForBackend`,
  `internal/vm/vm.go` `authFor`).
  That makes topic secrecy load-bearing — see threats T2 and T8 in the
  threat model. Both SSH dial paths prefer the ML-KEM-768/X25519 hybrid
  key exchange (classical exchanges remain as fallback —
  `internal/vm/vm.go` `sshKeyExchanges`). Topic entropy is fail-closed: a short `crypto/rand` read
  errors (returned by `NewTopic`, no panic path) rather than minting a guessable topic
  (`internal/ntfy/ntfy.go` `NewTopicFrom`, `NewTopic`), and two different
  tailcat addresses in one poll are refused immediately (`ErrConflict`), and poll redirects are held to the initial host — a cross-host or https-downgrade hop is refused (`pollClient`), so a ntfy-side redirect cannot bounce the poll at an internal host.
  The ntfy base URL and topic spliced into the cloud prompt's shell
  block are validated first (`internal/backend/cloud.go`
  `validPromptBase`, `validPromptTopic`), so shell syntax cannot be
  smuggled onto the VM through them. The tailcat server keeps a saved
  fixed-region key under a restart loop (`cloudPrompt`), so a server
  restart answers on the recorded address instead of stranding the
  session. On a sole Grok launch the same tailcat block is also
  written, base64-wrapped, as a boot terminal in the repo's personal
  Grok environment (`internal/backend/grokenv.go` `bootTailcat`),
  every write carrying a fresh whitespace nonce (`grokEnvMark` —
  counter plus `crypto/rand`, so a backward clock step or a replayed
  fixed clock cannot make Grok drop the write as a duplicate), so
  the VM starts tailcat at boot before the agent acts; it is restored
  after the address arrives, and a failed restore warns and leaves it
  armed until a rerun cleans it (threat model §2.1b/§5). It carries
  no secret value (topic, public key, pinned download only), and the
  client re-opens a finished Grok agent's turn with a fixed follow-up
  while the run still reports running (`Resume`, also held during an
  interactive `ssh` session and once during the address wait if the
  agent ended its turn before posting its address), never on an unknown
  provider status.
- Secrets (your microagent config and a fresh per-session deploy key) are
  uploaded only over SSH at mode 0600, and never appear in a cloud agent's
  prompt (`internal/cli/run.go`). The deploy key is deleted on `rm`/
  rollback, including a by-title sweep for a key whose create succeeded
  but whose ID was never recorded (`internal/github/github.go`
  `DeleteDeployKeysByTitle`). The cloud VM authorizes the public half
  derived from your private key file itself (`internal/vm/vm.go`
  `FileKeyPubAndErr`) — a stale sibling `.pub` is ignored (only warned
  about by `doctor`). The SSH private key never leaves your machine; the
  GitHub token is sent only as an `Authorization: Bearer` header to
  `api.github.com` (`internal/github/github.go` `TokenCtx`, `api`) —
  never to a machine, never on a release-asset download (which carries
  no `Authorization` header), and since `aa83770` the API client refuses
  redirects off that host or https-to-http downgrades, so the token
  cannot follow a redirect off-host (`apiClient`). The ntfy topic, the SSH public key, and the
  tailcat address do travel outside SSH (agent prompt, ntfy.sh).
- Downloaded releases (gauntlet, microagent, and `rvm-gauntlet update`)
  are fetched only from HTTPS URLs on GitHub hosts and SHA-256-checked
  against the checksum file from the same GitHub release (binaries stream
  to disk under a 512 MiB cap; the checksum file is capped at 16 MiB
  and its leading UTF-8 BOM is stripped before parsing;
  the release tag is confined to a single safe path component before
  use in cache paths — `internal/github/github.go` `validReleaseTag`,
  `checksumFor`; repo `owner/name` strings are likewise validated and
  escaped as two URL path segments on every `/repos/` call
  (`repoEscaped`), API JSON bodies are capped at 4 MiB (`api`), and the
  symlinked key/config/grok-token paths are refused on read (`OpenNoFollowRegular`
  in `internal/vm/vm.go` `readCappedKey`, `internal/cli/run.go`;
  `update` also refuses a symlinked install target, `refuseSymlinkDst`); backend statuses are enum-checked at the seam (`Status.Valid`/`StatusErrOf` coerces a foreign status to `Unknown`), session saves enforce the same 1 MiB bound `Load` checks, and the agy trusted-workspaces list is capped at 1024 entries (`maxTrustedWorkspaces`) instead of growing without bound.
  That detects corruption and mismatched assets; it is not a signature,
  and it does not protect against a compromised release itself (threat
  T1 in the threat model). The release workflow publishes SLSA
  provenance for every asset (including `checksums.txt`), but no
  client code here verifies it, so `update` remains same-origin
  checksum-only.
- A relative `SSH_AUTH_SOCK` is refused (absolute only, `vm.AgentSockErr`):
  it would otherwise dial against the launch cwd — a different or planted
  agent per directory. The `ssh` backend checks it at launch and `doctor`
  FAILs it; cloud backends ignore the variable (file key only).
- A relative `RVM_SSH_KEY` is refused in the dial paths themselves, not
  only at launch/`doctor` preparation (`internal/vm/vm.go` `KeyPathErr`,
  enforced in `fileKeySigner` and `auth`): `attach`/`ssh`/`status` from a
  different directory can no longer read a different (or planted) key file
  relative to that cwd. An unreadable `MICROAGENT_CONFIG` file likewise
  fails launch preparation and `doctor` up front instead of only at
  install time, after a machine was provisioned (`checkMicroagentConfig`,
  `internal/cli/run.go`).
- Session files planted or widened by another local user are refused at
  load: on Unix `Load` opens with `O_NOFOLLOW` and requires a regular file
  no wider than 0600 owned by you (1 MiB cap, checked via the open handle);
  on Windows only the symlink/non-regular refusal is portable
  (`internal/session/fileguard_unix.go`, `fileguard_windows.go`). A file
  crafted by your own user account is still trusted on shape alone (T9),
  except that a present `workdir` is pinned to the exact provisioned
  shape — `grok`: `/workspace`; `agy`/`ssh`: `~/.rvm/<id>/<repo-name>`
  from the file's own ID/repo (`internal/session/session.go` `validate`,
  `eabde34`) — and `setup.sh` refuses before its `rm -rf "$WORKDIR"` any
  value other than `/workspace` or `$HOME/.rvm/$ID/*`
  (`internal/remote/setup.sh`). The remote guard is a prefix check only;
  the exact pin is the client's.
- A relative `RVM_SSH_KEY` is refused on every key-read path (absolute
  only, `internal/vm/vm.go` `KeyPathErr`, enforced in `fileKeySigner`
  and the file half of `auth`): it would otherwise read a key from the
  launch directory. The release cache tree that holds the binaries
  `update` and launch execute is created mode 0700
  (`internal/github/github.go` `fetchRelease`); kill-stranded temp
  files beside their creators are swept once past their age bound
  (`internal/textbound/prune.go` `PruneStaleTempsAt`, regular files
  only).
- On the machine, gauntlet and microagent run as your SSH user with the
  uploaded secrets on the same filesystem. rvm-gauntlet provides no
  isolation between the workload (the repo being worked on) and those
  secrets beyond filesystem modes (threat T3). The one-shot `running`
  marker `run.sh` claims before starting gauntlet only prevents a replay
  from running gauntlet twice; it lives on the same filesystem as the
  workload and can be deleted by it — it is not isolation.
- Captured remote command output is bounded: `OutputCtx`/`UploadCtx` self-bound at 2 minutes (`runCtxTimeout`; there are no ctx-less `Output`/`Upload` wrappers) and captured stdout+stderr share a 32 MiB budget;
  cancelling a run closes the SSH connection. Local subprocess captures
  are bounded too (`git` 32 MiB stdout, `gh auth token` 64 KiB, `grok cloud
  send` 1 MiB under 2 minutes, `tmux` 1 MiB — `internal/textbound/textbound.go`
  `NewBoundedWriter`), and the `pull` bundle streamed from the machine is
  capped at 2 GiB (`internal/cli/cmds.go` `pull`, `maxBundleBytes`).
  Interactive `attach` and `logs` (`tail -F`) are streamed, not byte-capped
  (threat T11 in the threat model); the `rm` log salvage is capped at
  256 MiB (`internal/cli/cmds.go` `saveRunLog`, `maxLogBytes`), and the
  `rm` work check's machine commit listing is capped at 4096 lines
  (the remote command itself is bounded with `git log -n`, so a hostile
  machine history cannot stream unboundedly over SSH first),
  failing closed as `unchecked:` over the cap (`maxDrainCheckLines` in
  `drain`).
- Local tool calls are hardened against a hostile checkout or hung helper:
  `git` runs with `-c` overrides pinning the config keys that name a
  command (`core.fsmonitor` off, pager `cat`, hooks `<os.DevNull>` (platform null device),
  `core.sshCommand` batch-mode, credential helper empty,
  `protocol.allow=user`, `diff.external=` cleared,
  `core.attributesFile=<os.DevNull>`, plus per-driver concrete pins for
  any `filter.*`/`diff.*`/`merge.*` driver the repo config names
  (pin keys keep the driver name's exact case — git folds section and
  variable names but not subsections — with ASCII-only name folding,
  including dotted driver names pinned by their full name — and
  enumeration skipped only for driver-free `rev-parse`/`rev-list`/
  `config`/`remote`/`for-each-ref`/`cat-file` calls), with
  `GIT_CONFIG_*` environment stripped — `internal/gitrepo/gitrepo.go`
  `safeGitConfig`, `driverOverrides`, `driverFreeSubcommand`,
  `sanitizedGitEnv`; driver names containing `=` are pinned via the
  `GIT_CONFIG_COUNT` env tier since `c231860`, the same way in
  `scripts/rvm-git-safe.sh` via an `mktemp` pins file), and cancelling
  a local `git`/`gh`/`grok`/`tmux` client call kills its whole process
  group on Unix (`internal/execctx`; a 5s `WaitDelay` also bounds any
  descendant that escaped the group and holds the pipes; the daemonized
  tmux server itself is untouched); the
  same prefix ships as `scripts/rvm-git-safe.sh` for the operator's own
  interactive git in a checkout, which plain `git` would otherwise run a
  crafted `core.fsmonitor`/filter/textconv driver from the repo config
  (the tool's hardened calls cover only the tool itself).
  Terminal-facing output
  is single-line shaped, so a hostile tag or remote error cannot forge
  log lines (`internal/textbound/textbound.go` `SingleLine`).

## Reporting a vulnerability

No disclosure contact is published in this repository yet. Do not invent
one from this file: use the repository's normal maintainer channel (for
example a GitHub issue or private vulnerability reporting if the
maintainer enables it) and keep the report as concrete as possible —
affected command, backend, versions, and the code path involved.
Maintainers: publishing a contact, then linking it here, remains an open
item (see §9 of the threat model).

Supported versions: only the latest tagged release line is maintained
(`CHANGELOG.md` carries `## 0.10.2` as its newest released section below
`## Unreleased`, and `v0.10.2` is the latest tagged release; the next tag
renames `## Unreleased` to its version). Security fixes land in a new tagged
release (version and CHANGELOG section kept in sync at release time) and
are picked up by `rvm-gauntlet update` (on Windows that command now
refuses up front, before any token lookup, API call, or download, since
no Windows release binary ships; `update --check` still reports the
latest tag — `internal/cli/update.go` `update`, `43c96b0`), which refuses to downgrade a
build ahead of the latest release (`internal/cli/update.go` `update`,
`internal/cli/update.go` `olderThree`, over `internal/version`) and keeps the replaced
binary beside the executable as `<binary>.prev` (one generation) so a
bad release rolls back locally without a re-download
(`internal/cli/update.go` `replaceFile`); older releases are not
patched after a successor ships, so staying on the latest release is
the support policy. While the project
is 0.x, SemVer permits breaking changes in a minor release; any such
change is flagged under "Breaking" in CHANGELOG.md.
