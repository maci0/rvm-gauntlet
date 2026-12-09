# Threat model: sortie

Last reviewed: 2026-12-09 (launch profiles, the `up` command, and the sortie rename: §2.1, §2.1c, §2.3, §6; before that 2026-12-08, through 0.10.2 plus the Unreleased commits after 3eb0fd9
to 57fbb3f, and the Unreleased commits after it through d75cb31, plus the
Unreleased commits after it through 28e01fc, plus the Unreleased commits
after it through ab184eb, plus the Unreleased commits after it
through 43c96b0/eabde34). Scope: this repository as of that date, read from
code and deployment artifacts. Includes the same-day commits after c0b4e5a:
bounded remote runs (9838f79), API retry/status contracts (3040c17),
Unicode identity handling (80f7534), run.sh/`rm` idempotency (44bee28),
the follow-ups after 460ed9d — prompt conflicting-address refusal
(15a384a), topic entropy + agent-call bounds (41ef8ba), `ls`/`doctor`
personal-data stops (81764b9), unified session ID gate (c08d746),
CI/release wiring (7aec870), bounded subprocess captures + HTTP
connection reuse (3888a82), non-destructive `rm` log salvage (b2a9281),
CycloneDX SBOM + `gomod` dependabot (ed0a481), bounded cleanup calls
(31f0354), concurrent-rerun convergence (521659b) — and the later
same-day commits after it (through `f673366`): portable paths
(30dba33), Unicode trust/display/load (00ccc7b), dead-wrapper deletion
(e40c804), bounded log salvage + `rev-list` (72654ed), idempotent
release/agy/pull reruns (40ab044), timed gate + nightly race (40efdea),
clock/entropy/sleep seams (f279432), tag confinement + snippet escapes
(2eac05c), GitHub/retry fuzz + host-user contract (dae5e3c), ssh exit
propagation + unified help (fbfc6d3), pinned module fetching + PIE +
full checksums + race gate (c0f9af2), race-free budget + atomic
evidence + safe trust lock (28dd8b9), Unicode alignment (48e765f),
and the host-test correction + corrupt `wait` exits (f673366), grok
provision-rerun agent adoption (deb113e), `rm` bad-ID usage gate
(3a9e9f5), and CLI exit-code/stream/help corrections including bounded
`ssh` remote exits (8476d6f) — and the later same-day commits after it
(through `6ce94a8`): backend↔transport pairing in the session model
with fail-closed `authFor` (`56e93f3`), masked-error surfacing, output-
overflow naming, and parent-cancel visibility in address waits
(`95e7ad9`), and atomic draft-first release publish, Zig index
URL/shasum validation, and per-run tailcat prompt temps (`87dd23a`)
— and the same-day commits after `55793fc` through `11b973f`: cloud
prompt + deploy-key-delete rerun safety (`d523775`), valid TOML
escapes/quoting + agy settings-number preservation (`4d2281e`), clock-skew-immune
trust lock (incl. stale-break recheck) and version-ordered cache prune (`319b3d2`), concurrent-write
serialization (`9331e83`), swallowed sync/cancel surfacing (`3eb9ad8`),
empty-home/CRLF fixes (`93e2ac8`), derived cloud pubkey (`cd9fc5d`),
terminal-escape stripping/single-line shaping + PQ-first
(ML-KEM-preferred) SSH kex (`96df260`), Unicode
settings/host/key/display hardening (`122968a`), home-collapse in
shareable errors (`e1f1bf1`), gate tightening +
gate-failure propagation + ambient build-env pinning (`a67c9e0`, `c99ccba`),
port canonicalisation (`ba997c4`), `ls`/`ssh` break notes + changelog
non-empty/content gate (`262f795`), repo-local git-config pinning + tmux argv
guard (`12ba10b`), `shasum` probe + `env bash` shebangs (`dbecc2d`),
release-tag/TOML fuzz (`e8eee3d`), injected clock/sleep in retry paths
(`bbc50d9`), race/CI timing artifacts (`62833eb`), empty-label host +
key-error home collapse (`ce2442c`), process-group cancel + stale
tailcat-dir cleanup (`05f69a2`), `DisplayPath`/`RedactFSErr` single home in `textbound`
+ one-load key derivation (`c9ca080`), and corrupt-session isolation + cloud force-drop evidence
(`11b973f`) — and the same-day commits after `11b973f` through `c162fff`:
corrupt-store surfacing + blind-release gate (`0561cd3`), status-output
sanitization (`f755c13`), git filter/textconv/merge driver neutralization
(`ea53739`), invisible/separator-rune tightening (`137f331`), bounded ntfy
wait + retry-overflow cap (`a192ac4`), deploy-key title sweep + torn-trust
repair + clone/exit-code convergence (`f83e7b4`), sibling-safe home
redaction + truthful bounded counts (`7d6fa09`), config fail-fast + doctor
cache check (`a667b16`), store-ancestor fsync + force-rm log-dir tightening
(`ab145e0`), redirect-flag/tailcat-liveness race guards (`a6c6a2c`),
subprocess `WaitDelay` pipe bounds (`28a0895`), portable shell fallbacks
(`158adb6`), unknown-grok-status fail-closed (`c162fff`), plus dropped `vm`
textbound aliases (`f68d39e`), scoped release token (`22a5ec2`, untracks
build outputs), and double-dash long-flag help (`83bb507`) — and the
same-day commits after `c162fff` through `30e5649`: shared release
fetch + bounded `rm` drain check (`bd1be6b`), Unicode case/normalization
preservation at text boundaries incl. mixed-case git driver pins and
surrogate-rejecting TOML unquote (`23affbd`), swallowed close/writer
error surfacing (`b9e0d56`), driver-free `git` subcommand fast path
(`f76f245`), dead-wrapper deletion (`fd0ca96`), hermetic fixture tokens
(`3521025`, `1035f57`), and SBOM fail-on-unclassified-module
(`30e5649`) — and the same-day commits after `30e5649` through `b281bc6`:
durable `rm` log dir + update `.prev` rollback (`d42eb6d`), `SyncDir`/
`HomeDir` single homes in `session`/`textbound` (`60df808`), remote
`git log -n` bound on the drain check (`66fc06d`), negative deploy-key
ID rejection (`12fa619`), and verified-upload release publish
(`b281bc6`) — and the same-day commits after `b281bc6` through `2ee4da7`:
purpose-stated cloud prompt + exclusive `SaveNew` session reservation over
origin/main (`9539e50`, landed `dc11f4d`), prompt URL-part validation +
repo API path escaping + 4 MiB API body cap (`578cf5f`), dotted git driver
neutralization (`eb2654b`), cloud-agent orphan self-release via
`ConnectedFile`/`orphanAfter` + agy `--log-file` refusals (`e47d8bb`,
also `dc11f4d`), relative path env refusal at dispatch (`4e5c2a0`),
proxy-only fetch + SBOM union over release targets (`8b4d4b6`),
`go-fix`/py-compile/shellcheck `--norc` gate pinning
(`8b4d4b6` sibling `8b16ccd`), pinned govulncheck nightly reachable-vuln
scan (`569f511`), saved fixed-region tailcat key under a restart loop
(`7ab8fbd`), the 0.2.0 release (`78a2662`), update
equality/rollback-copy correction (`9e41898`, `c2b02e7`), dead-URL/
tag-wrapper deletion collapsing the download allowlist to
`urlAllowed`/`safeParsedDownloadURL` (`50c6b91`), BOM/grapheme/Unicode
env-padding handling (`7f7baf5`), `--` terminator in hand-parsed
subcommands (`0a3ecbf`), invalid-UTF-8 display replacement + branch
validation (`af04235`), samePath gone-path correction (`7e5e0cb`), torn
grok trust-section repair (`f81ccf8`), trust-lock/attach clock-sleep
wiring (`1e9c3c5`), tested `TestCheck` toplevel correction (`2ee4da7`),
dependabot workflow bumps (`f8a110b`, `6519763`, `f5ab2dc`), pinned
remote fetches + SLSA provenance attestation + fail-on-missing-license
at release (`5d58867`, `.github/workflows/release.yml` `provenance`
job), persisted ntfy topic so cloud provision reruns converge
(`d6c89f7`, `provisionCloud`/`Session.Topic`/`validTopic`),
shipped-tag vuln scan + derived changelog gate (`4bb6342`, `Makefile`
`vuln`/`check`), dead-wrapper/duplicate-helper removal (`e98f2f9`:
`textbound.IsHex` single home, deleted `vm.HasFileKey`), and
Unicode-space unification for tokens/`TERM`/session fields
(`6036f54`: `TrimEnvToken` edge format-runes, `hasBadTermChars`
Unicode spaces, `hasVariationSelector` user/agent gate) — and the
same-day commits after `6036f54` through `c6fc993`: foreign-session
refusal at load (`930d643`, `openSessionFile`: unix regular-file +
0600-or-tighter + uid match + no-follow via the open handle; Windows
symlink/Lstat only), pooled HTTP clients + keepalive-leak stop
(`eb7fde0`), ambient build-env pinning (`3412293`, `GOENV=off`,
`GO111MODULE=on`, `GOROOT`/`GOTMPDIR` unexported), session-file size
cap (`fcb62ca`, `maxSessionFileBytes` 1 MiB via the open handle),
reframed git-config driver listing (`c6d7557`, NUL-delimited
`--show-scope -z`), swallowed-error surfacing + stalled-run bounds
(`0c1ad07`, `pullTimeout`/`setupTimeout` 15 min, `OnceWriter` stream
writes), shared `HasControl`/`SyncDir` homes (`3fa73d4`, both in
`internal/textbound`), durable `update` `.prev` + `pull` bundle before
ack (`bcd3297`), intermediate error-print sanitization (`a556b27`,
`SingleLine` at `attach`/`ssh` reconnect, `ls`, `drain`, `rollback`),
`-help`/`-version`/`doctor`-help dispatch (`612ee0f`), workflow-shell
gate + shell default cases (`af103ae`, `check_workflow_shell.py`),
relative `SSH_AUTH_SOCK` refusal (`c6fc993`, `AgentSockErr`: ssh
`prepare` + `doctor` only, `auth()`/`authFor` stay total), fail-fast
`make release` without `VERSION` (`45f2f33`), and `TERM`/branch-gate
alignment (`818048d`/`3fa73d4`: Unicode-space `TERM` fallback,
`ValidBranch` via `textbound.HasControl`), the 0.3.0-0.10 releases
(`e718908`..`c4833c0`, through HEAD `c4833c0`): grok boot-terminal tailcat +
agent-resume (`eaa886e`, `72988aa`, `internal/backend/grokenv.go`),
installed-version probes in `ls` (`8cb0a0f`), mistyped `--rvm-` refusal +
closest-match hint (`bc5100a`), dashed-subcommand refusal (`8cb0a0f`),
`GIT_SSH_COMMAND` deploy-key export (`82cfd99`), cloud
`commit.gpgsign`/`tag.gpgsign` off in the checkout (`03eb3ba`), restarted-
tailcat address-line wait (`4b343f3`), stale-temp sweeps + simulated-clock
injection (`a8bb637`, `c4833c0`, `internal/textbound/prune.go`),
release-cache 0700 + `scripts/sortie-git-safe.sh` (`53ceb41`),
relative-`SORTIE_SSH_KEY` refusal in dial paths + readable-config check
(`3a4adc5`), cloud dependency-install step + `--rvm-message` (`a714ec6`),
finished-agent listing (`b0aaa55`) — and the Unreleased commits after
`3eb0fd9` through `57fbb3f`: queued/paused grok states + resume during the
address wait (`fdf7554`), windows dir-sync portability (`14628d8`, new
direct `golang.org/x/sys` require), capped-writer count fix + snippet/paging
dedup (`1f4f739`), agent-held resume during interactive `ssh` (`9f4bd20`),
fuzz for the grok env splice and git-identity parsers (`57fbb3f`), permanent
ntfy poll surfacing (`b7c6c50`), trim/compare/measure units (`18a2b9f`),
help-spelling unification (`e75d35f`), redacted backend warnings
(`2e68eba`), bounded token/config reads (`de8f94d`), synced remote uploads
and run markers (`6985702`), and the doc/comment corrections (`4c3d93e`,
`f597c3a`, `de1552d`) — and the Unreleased commits after `57fbb3f`
through `d75cb31`: API token-redirect confinement (`apiClient`,
`aa83770`), `=`-named git driver pins via the `GIT_CONFIG` env tier
(`c231860`), no-follow credential reads (`OpenNoFollowRegular` for the
SSH key and microagent config; symlinked update target refused,
`ccdf1aa`, `cabcfbb`), missing-home/relative-cache fail-fast
(`f9003a0`), exact-document normalized-decimal `sameJSON` so a hostile
Grok env document cannot wedge or skip a launch (`f42c89d`), full-RELRO
PIE + pinned `GOMODCACHE` (`2a55e3b`, `d639af8`), test-collection gate
(`c4a5e4d`), bounded child/HTTP/file reads with tmux now under `execctx`
(`cabcfbb`, `1f1a579`), supervised `pull` sync (`1017e1f`), and the
invisible-format/NFC completion (`2131b86`) — and the Unreleased
hardening after `d75cb31` through `2b03014`/`28e01fc`: ntfy poll
redirect confinement (`pollClient`, 2b03014), symlinked grok
credential refusal (`grokToken`, 2b03014), agy trusted-workspace cap
(`maxTrustedWorkspaces`, 28e01fc), backend status-enum coercion at the
seam (`Status.Valid`/`StatusErrOf`, 106d69a), session size bound at the
write seams (`save`, 106d69a), first-save ancestor fsync including the
store dir itself and no-address `rm --force` dropped-work evidence
(27ccb2f), no-follow `checkMicroagentConfig` predicting install
exactly plus rejected-backend naming (95eacca), and shareable-error
personal-data redactions (`parseHost`, `validPubkey`,
`trustGrokFolderAt`/`trustAgyWorkspace`, `sessionGone`,
`downloadTo`; d8dcf18) — and the Unreleased commits after `28e01fc`
through `ab184eb`: parallel buffered `make check`/`make cross` batches
with per-step failure propagation (`ee4b0ef`, `gate_run`/`gate_wait`,
`Makefile`), workflow timeout gate + pinned shellcheck fallback +
fail-closed flag-drift check (`3507ab9`, `_jobs_without_timeout`,
`_assert_flags_match_makefile`, `scripts/check_workflow_shell.py`),
dead-test-residue removal with no behavior change (`1d4f56c`),
SBOM `go list` flags pinned to the shipped set (`1803b83`,
`scripts/make-sbom.py` `compiled_modules`), monotonic gate timings +
fresh grok-env nonce (`4560b96`, `time.monotonic` in `Makefile`,
`grokEnvMark` in `internal/backend/grokenv.go`), bounded deploy-key
paging with early exit + synced-map `pull` fsync skip + ASCII-fold
env-strip fast path (`cb8c2c3`, `listDeployKeys` match, `synced`,
`asciiFoldEq`/`asciiFoldEqEnv`), and help/doctor wording (`ab184eb`,
`help expects at most one command`, `doctor` see-help pointer) — and
the Unreleased commits after `ab184eb` through `43c96b0`/`eabde34`:
session `Workdir` pinned to the exact provisioned shapes in `validate`
plus a remote `setup.sh` guard before its `rm -rf "$WORKDIR"` publish
step (`eabde34`, `internal/session/workdir_validate_test.go`), and
Windows self-update refused up front in `update` (before token lookup,
release API, and any download; `update --check` exempt) with the
declared Python floor corrected to 3.10 (`43c96b0`, `Makefile`,
`CONTRIBUTING.md`). No endpoint, boundary, or asset was added or
removed; no threat ranking changed.
Owner and review cadence are not named in this
repository; that is an open organizational item (see §9), not invented here.

sortie is a single-user Go CLI (`cmd/sortie/main.go` →
`internal/cli`). It checks a local git repo, downloads gauntlet and
microagent releases, starts a remote machine (Grok cloud VM, Antigravity
environment, or a user-owned SSH server), uploads binaries and secrets to it
over SSH, runs gauntlet there in tmux, and pulls results back. It has no
network listener, no multi-user or tenant surface, and no server-side
authentication of its own: every trust decision is delegated to SSH, TLS to
GitHub, ntfy.sh, and the cloud providers, or the secrecy of a random value.

This is a starter model. It covers the internet-facing and authentication
boundaries first. Vulnerability fixes belong to sec-review, CVE inventory to
deps-review, and endpoint authorization to authz-review; findings here are
recorded as threats with locations, not fixed.

## 1. Risk-ranked summary

| # | Threat | Boundary | Impact / exploitability | Evidence |
|---|---|---|---|---|
| T1 | Release integrity is same-origin only in the client: binary and its SHA-256 come from the same GitHub release, and `update` replaces the running executable. A compromised release account/workflow ships a matching checksum. No signature is checked anywhere in the client. Since `5d58867` the release workflow also publishes SLSA provenance (`.github/workflows/release.yml` `provenance` job, subjects = binaries + SBOM + LICENSE/THIRD-PARTY + `checksums.txt`) and fails the release unless `sha256sum -c checksums.txt` verifies and a license exists for every module — but neither `update` nor the download path verifies that provenance, so it aids downstream auditors, not this client (T1 unchanged for `update`; on Windows `update` now refuses before any token lookup, API call, or download — `43c96b0` — since no Windows release binary ships, which removes that platform's network/download surface without changing same-origin trust on supported platforms). | Build → local runtime | Critical impact (code execution as the user on next run); needs GitHub/release compromise | `internal/github/github.go` `FetchLatest`, `checksumFor`; `internal/cli/update.go` `replaceFile`; `.github/workflows/release.yml` `build`/`provenance` |
| T2 | A fake tailcat address posted to the ntfy topic is accepted when it is the only report in a poll, and the SSH host key on that path is not checked (`InsecureIgnoreHostKey`). Two different addresses in one poll are refused promptly (`poll` `ErrConflict`, returned at once by `WaitAddress` rather than after the full timeout), but a lone early fake still wins. Anyone who learns the topic (it travels inside the cloud-agent prompt) can point the client at an attacker VM: dialing it, offering it the key-file signer, and presenting a fake interactive session. | Cloud agent → local client (via ntfy.sh) | High impact; needs topic disclosure. Private keys are never sent, but the client will talk to, and offer the file-key signer to, the wrong server | `internal/ntfy/ntfy.go` `WaitAddress`, `poll`, `addrRe`, `NewTopic`, `NewTopicFrom`; `internal/vm/vm.go` `dialTailcat`, `authFor`, `fileKeySigner`; `internal/backend/cloud.go` `cloudPrompt` |
| T3 | Secrets on the machine (`microagent.toml`, `deploy_key`) are usable by every process running as the SSH user there — including gauntlet, microagent, and anything the cloned repo or a prompt-injected agent induces them to run. sortie adds no isolation between the workload and the secrets; `--sandbox-write` is a gauntlet flag it merely forwards or adds, and subcommands get none. | Local client → remote workload | High impact if repo content or the cloud agent is malicious; by-design access is the exposure | `internal/cli/run.go` `install`; `internal/remote/run.sh`; `internal/remote/setup.sh` |
| T4 | Secrets persist on the machine until wipe: queued behind VM recycling on cloud backends (minutes to 40+ after release), and left in place on an unreachable SSH server when `rm --force` forgets the session without wiping. Since `11b973f` that forget — ssh or cloud alike — first fsyncs an `ID.dropped` `unreachable:` record (see T4/§6), including a cloud agent launched whose address never arrived (27ccb2f), but the machine files themselves still remain. | Remote machine at rest | High impact (long-lived config; deploy key is dead only after GitHub-side deletion succeeds); needs machine/provider access | `internal/cli/cmds.go` `removeOne`, `drain`, `wipeCmd`; `internal/cli/run.go` `rollback` (cloud rollback does not wipe); README.md Status section |
| T5 | Per-session deploy key is write-capable (`read_only: false`) for its whole lifetime and stays valid on GitHub until `rm`/rollback deletion succeeds. Lost local state means a live write key nobody remembers. A lost create response is now reconciled (`FindDeployKey` adopts a server-side key by title+pubkey before degrading to keyless, `internal/cli/run.go` `start`), so that leak path is closed; keys whose record is lost other ways (deleted session file) remain. `DeleteDeployKey` retries transient failures (bounded, idempotent by key id; converges on 404) so `rm`/rollback does not strand on the first 503 or lost response (d523775, `retrySafeDelete`), and `rm`/rollback also sweep by unique title (`DeleteDeployKeysByTitle`, `f83e7b4`) — covering a key whose ID never reached the session file (kill in the create-to-save window); a lost session file itself still strands its key. | Remote machine → GitHub | Medium-high: full push rights to one repo | `internal/github/github.go` `AddDeployKey`, `FindDeployKey`, `DeleteDeployKeysByTitle`; `internal/cli/run.go` `newDeployKey`, `start`, `rollback`; `internal/cli/cmds.go` `removeOne` |
| T6 | Launching a backend permanently auto-trusts the local folder in that provider's client (`grok`: appends `trusted = true`; `agy`: adds to `trustedWorkspaces` and launches with `--dangerously-skip-permissions`). Running once in an untrusted clone grants lasting trust. | Local client → provider CLIs | Medium; triggered by the operator's own invocation in a hostile checkout | `internal/backend/grok.go` `trustGrokFolder`, `launch`; `internal/backend/agy.go` `trustAgyWorkspace`, `launch` |
| T7 | `pull` streams a git bundle from the machine and `git fetch`es it locally. Cloud commits now go out unsigned: `setup.sh` sets `commit.gpgsign`/`tag.gpgsign` false (`03eb3ba`) because Grok VMs sign with the provider's key — unsigned is honest, but it means `pull` can no longer distinguish provider-signed from forged commits by signature either. A compromised machine (or a fake one via T2) controls bundle/object content fed to the local git parser and to whatever the operator later checks out. | Remote machine → local repo | Medium; needs a hostile machine | `internal/cli/cmds.go` `pull`, `worktreeCmd` |
| T8 | SSH key offering is split by transport: the ssh backend offers the key file plus every ssh-agent key (`auth`), while a cloud tailcat server gets only the key-file signer that server authorizes (`authFor`/`fileKeySigner`, no agent). Residual: unrelated agent keys are still presented to your own ssh server, and the single file-key signer is offered to any lone fake tailcat address that wins T2. | Local client → SSH server | Medium-low: signatures are bound to that session, so they are not replayable to another server | `internal/vm/vm.go` `auth`, `authFor`, `fileKeySigner`, `KeyPath`, `HasUsableKey`/`FileKeyPubAndErr`; `internal/cli/doctor.go` backend-matched key check (cloud: `FileKeyPubAndErr` only, ssh: `HasUsableKey`) |
| T9 | Local state is shape-validated on load but not authenticated: session JSON fields (dial address, SSH user, workdir, base commit, deploy-key ID) must be well-formed (unknown keys, trailing data, filename/id mismatch, unknown backend/transport rejected in `Load`, backend↔transport pairing enforced in `validate` (`validTransportForBackend`, 56e93f3: `ssh`↔`TransportSSH`, cloud backends↔`TransportTailcat`, empty transport only with empty addr), a non-UTF-8 file rejected outright in `Load`, invisible/bidi/format and C1 characters rejected by `textbound.HasControl`; fuller field-shape checks in `validate`, called by `Load`/`save`/`Save`/`SaveNew` (no `Claim` method exists — exclusive reservation is `SaveNew`'s atomic `Link`, `9539e50`), incl. negative `DeployKeyID` rejected `12fa619` — every reader tests `!= 0`, so `-1` would read as a present key naming a key that cannot exist; since `eabde34` a present `Workdir` must equal exactly the shape its backend provisions — `grok`: `/workspace`, `agy`/`ssh`: `~/.sortie/<id>/<repo-name>` derived from the file's own ID/repo (`backend.Workdir`, `internal/backend/backend.go`) — so `/`, `~`, a sibling session's checkout, or another backend's shape is rejected at `Load`/`Save` (`internal/session/session.go` `validate`, `workdir_validate_test.go`); empty `Workdir` stays loadable for minimal legacy files that never reach `setup`) yet a second local user cannot plant one: since `930d643` `openSessionFile` (the one funnel behind `Load`/`List`/`Resolve`) opens with `O_NOFOLLOW` on unix and refuses a non-regular, wider-than-0600, or foreign-uid file, sized/checked via the open handle (`internal/session/fileguard_unix.go`, `maxSessionFileBytes` 1 MiB, `fcb62ca`); on Windows only the symlink/non-regular refusal is portable (`fileguard_windows.go` — no uid/perm check). A same-user writer can still craft a well-formed file that later commands act on. Gauntlet args (which may contain secrets) are still stored in plaintext in the session file, but `ls` no longer prints them: the ARGS column was dropped (81764b9, `internal/cli/cmds.go` `list` prints ID/BACKEND/MACHINE/REPO/AGE/KEY and the versions RVM/GAUNTLET/MICROAGENT (GAUNTLET and MICROAGENT read from each running machine's `--version` output and saved), which `validate` restricts to a 64-byte `[A-Za-z0-9.+_-]` charset), and `doctor` prints paths via `DisplayPath` and never echoes stray gauntlet args. State dir is chmodded 0700 on every save, tightening a pre-existing wider dir. Since `11b973f` one corrupt file no longer blocks the rest: `List` skips it and names it in a joined error, `ls` warns and lists survivors, `Resolve` by repo ignores it (explicit-id `Load` still fails strict), and only `rm --all` fails closed on that error; since `0561cd3` an all-corrupt/unreadable store also fails closed in `Resolve` (`no usable session`, never a false empty-store). | Local disk → client logic | Medium-low: mostly same-user attacker | `internal/session/session.go` `Save`, `SaveNew`, `Load`, `List`, `Resolve`, `validate`; `internal/cli/cmds.go` `list`, `drain` |
| T10 | Zig toolchain is fetched from `ziglang.org` using the URL and SHA-256 from the same index document (same-origin trust), then cached shared across sessions in `~/.sortie/zig/<version>` and reused without re-verification (`[ ! -x "$z/zig" ]` guard); extraction stages per-call via `mktemp` (`zig_tmpdir` under `~/.sortie/zig/.install-XXXXXX`, tar via `mktemp` in the session dir, both under an `EXIT` trap) and publishes to the shared cache only if still absent, so concurrent installs no longer share a staging dir or tar name (7aec870, 521659b, `setup.sh` Zig block; downloads time-bounded, `-m 60` index / `-m 300` tarball). The version string is parsed from the repo's `build.zig.zon` but token-validated before use as a path/curl/jq input (plain `[0-9A-Za-z._-]` version, no leading dot or `..`). The index entry itself is now validated before use (87dd23a): the tarball URL must be `https://ziglang.org/*` and the shasum exactly 64 lowercase hex, so a poisoned/malformed entry cannot steer `curl` to another host (or a leading-dash flag-like URL) or feed `sha256 -c` a crafted line whose file side escapes the tar path; both Zig curls pin `--proto '=https' --tlsv1.2` since `5d58867`, so a redirect cannot downgrade scheme/host before the URL check runs; same-origin trust in ziglang.org itself remains. | Repo + ziglang.org → remote machine | Medium-low: poisoned index or poisoned shared cache executes on later runs | `internal/remote/setup.sh` (Zig block) |
| T11 | Resource exhaustion, partly bounded now: captured remote output is capped (shared 32 MiB stdout+stderr budget in `OutputCtx`, stderr in `UploadCtx`) and `OutputCtx`/`UploadCtx` self-bound at 2 minutes (`runCtxTimeout`; there are no ctx-less `Output`/`Upload` wrappers); cancelling a `RunCtx` closes the whole SSH connection (`context.AfterFunc` → `v.Close`). Still unbounded in bytes or time: interactive attach (reconnects until cancelled), `logs` (`tail -F`), and streamed `RunCtx` via `streamCmd` on the caller's ctx (no byte cap; ended by ctx cancel/`Close` in `streamCmd`). Bounded since 72654ed: the `rm` log salvage is capped at 256 MiB (`maxLogBytes`, `textbound.NewBoundedWriter` in `saveRunLog`), and the `rm` work check's remote commit listing is capped at 4096 lines (`maxDrainCheckLines` in `drain`, `bd1be6b`; over the cap fails closed as `unchecked:`, never a truncated evidence list). Bounded since 3888a82/521659b: the `pull` bundle is capped at 2 GiB (`maxBundleBytes`, `textbound.NewBoundedWriter`); local `git` stdout capped at 32 MiB with a 64 KiB stderr snippet (`maxGitOutputBytes`, `GitCtx`); `grok cloud send` at 1 MiB stdout / 64 KiB stderr under a 2-minute timeout (`maxGrokOutputBytes`, `grokLaunchTimeout`); `tmux` calls at 1 MiB (`maxTmuxOutputBytes`); `gh auth token` at 64 KiB; the restore-path `git config --get` read at 64 KiB under execctx (`maxGitConfigBytes`, `runGitConfig` in `internal/session/session.go` — it was the one local capture still on unbounded `Output()`); `git cat-file --batch-check` replies bounded per query (`localObjectsCtx`); rollback wipe now runs under `RunCtx` with `rollbackTimeout` (2 minutes); `setup.sh` and the `pull` bundle stream now self-bound at 15 minutes (`setupTimeout` in `internal/cli/run.go` `start`, `pullTimeout` in `internal/cli/cmds.go` `pull`, `0c1ad07`); a failed local write in a streamed run now fails that run instead of truncating silently (`textbound.OnceWriter` in `streamCmd`, `0c1ad07`). Since `05f69a2` cancelling a local `git`/`gh`/`grok`/cat-file call kills its whole process group on unix (`internal/execctx` `Command`: `Setpgid` + group `SIGKILL`, so grandchildren holding output pipes do not outlive the call; since `28a0895` `WaitDelay=5s` (`waitBound`, also on Windows and on the `tmux` calls as `tmuxWaitDelay`) bounds `Run`'s pipe wait when a descendant escaped the group and holds the pipes past the ctx deadline; since `cabcfbb` the agy `tmux` client calls also run through `execctx.Command` — the tmux server daemonizes, but the client invocation is group-killed on timeout like every other local child, with `tmuxWaitDelay` still bounding its pipe wait). `textbound.Writer` is mutex-serialized (`9331e83`) because `x/crypto/ssh` copies stdout/stderr from separate goroutines onto one writer. Since 95e7ad9 a budget refusal is named, not a bare short write: `cappedWriter.overflow` records the refusal and `OutputCtx` reports `output exceeds %d byte limit` (`boundedRunBytes`) wrapping the cause; since `1f4f739` `cappedWriter.Write` reports the accepted count (`written`), not the offered length, per the `io.Writer` contract — a caller (`io.Copy`) otherwise believes refused bytes were consumed and drops them silently (`internal/vm/vm.go` `cappedWriter.Write`, fuzzed in `internal/vm/fuzz_capped_test.go`). Release binaries stream to disk under a 512 MiB cap (checksum file capped at 16 MiB, held in memory), and the release cache keeps only the newest 2 tags per repo (`pruneReleaseCache`, numeric version order via `version.Compare`, `319b3d2`); `ls` probes run on a fixed worker pool capped at 8 workers (1-minute timeout each, `listProbes`); since `8cb0a0f` a `Running` probe also refreshes installed versions under a separate 20 s bound (`versionProbeTimeout`, `refreshVersions`); since `a8bb637` SIGKILL-stranded publisher temps are swept past `StaleTempMaxAge` (`textbound.PruneStaleTemps`, regular files only, `pull` at `2*pullTimeout`) so crashed bundles/logs cannot accumulate unbounded. | All network boundaries | Low: local/self-inflicted or compromised-server driven | `internal/vm/vm.go` `runCtx`, `runCtxTimeout`, `boundedRunBytes`, `cappedWriter`, `Attach`, `Interactive`; `internal/cli/cmds.go` `pull`, `maxBundleBytes`, `streamCmd`, `logs`, `list`, `listProbes`, `saveRunLog`, `localObjectsCtx`; `internal/cli/run.go` `rollback`, `rollbackTimeout`; `internal/github/github.go` `downloadTo`, `maxAssetBytes`, `maxSumsBytes`, `pruneReleaseCache`; `internal/gitrepo/gitrepo.go` `GitCtx`, `maxGitOutputBytes`; `internal/textbound/textbound.go` `NewBoundedWriter`; `internal/backend/grok.go` `maxGrokOutputBytes`, `agy.go` `maxTmuxOutputBytes` |
| T12 | Local tools (`git`, `gh`, `grok`, `agy`, `tmux`) are found via `PATH` and run with the caller's environment and repo working directory; env vars (`SORTIE_SSH_KEY`, `MICROAGENT_CONFIG`, `GH_TOKEN`/`GITHUB_TOKEN`, `XDG_STATE_HOME`, `XDG_CACHE_HOME` (handled in `cacheDir`, blank = unset; `LocalAppData` on Windows in that fallback, absolute-only since `158adb6`), `SORTIE_BACKEND`, `SSH_AUTH_SOCK` (absolute only since `c6fc993`: relative refused by `AgentSockErr` in ssh `prepare`/`doctor`; `auth()` also refuses to dial one; cloud backends ignore it)) redirect key, config, token, state, and cache locations (path envs `SORTIE_SSH_KEY`/`SSH_AUTH_SOCK`/`MICROAGENT_CONFIG`/`XDG_STATE_HOME`/`XDG_CACHE_HOME` trim ASCII whitespace only, so a leading Unicode space stays a distinct path; `SORTIE_BACKEND`, `GH_TOKEN`/`GITHUB_TOKEN`, `TERM` and `--rvm-*` values trim Unicode whitespace and invisible format runes at the edges (`textbound.TrimEnvToken`, `6036f54` — ZWSP/bidi/BOM edge padding dropped, interior kept); blank counts as unset except blank `--rvm-backend=`/`--rvm-host=`). | Operator environment → CLI | Low for the intended single-user invocation; relevant when scripts/automation wrap the CLI | `internal/gitrepo/gitrepo.go` `GitCtx`; `internal/github/github.go` `TokenCtx`; `internal/vm/vm.go` `KeyPath`, `auth`; `internal/session/session.go` `DefaultStore`; `internal/cli/cli.go` `parseRunFlags`, `cacheDir`; `internal/cli/run.go` `microagentConfig` |

## 2. Attack surface inventory

### 2.1 Entry points in code

Local CLI (the only user-facing surface; all in `internal/cli/cli.go`
`dispatch`/`parseRunFlags`, usage text there and in README.md):

- Subcommands: `up` (launch; a bare invocation prints help), `attach`, `logs`, `ssh`, `status`, `wait`,
  `pull`, `ls`/`list`, `rm`, `doctor`, `update`, `version`/
  `--version`, `help` (`internal/cli/cli.go` `dispatch`). `doctor` is not
  purely local: for the ssh backend it dials the server and probes remote
  tools (`internal/cli/doctor.go` `probeServer`).
- `up` flags: `--backend`, `--host`, `--message`, `--detach`, `--keep`, `--profile`,
  `--profile-file`, `--env-file`, `--image`, `--help`; only the arguments after `--`
  reach the profile, and any other flag or bare argument is a usage error before a machine starts (`parseRunFlags`). `doctor` takes only `--backend`/`--host`.
- Environment: `SORTIE_BACKEND` (`internal/cli/cli.go`), `SORTIE_SSH_KEY` and
  `SSH_AUTH_SOCK` (`internal/vm/vm.go`), `MICROAGENT_CONFIG`
  (`internal/cli/run.go` `microagentConfig`), `GH_TOKEN`/`GITHUB_TOKEN`
  (`internal/github/github.go` `TokenCtx`), `XDG_STATE_HOME` (absolute only;
  relative rejected at dispatch via `StateDirErr`, `doctor` FAILs the
  session-state line, `internal/session/session.go` `DefaultStore`),
  `XDG_CACHE_HOME` (absolute required; blank counts as unset and falls
  back to the platform cache dir, `internal/cli/cli.go` `cacheDir`),
  `LocalAppData` (Windows only, absolute-only — a relative value is
  ignored, `158adb6` — used by `cacheDir` when `XDG_CACHE_HOME`
  is set-but-blank before falling back to `~/.cache`), `TERM` (Unicode-trimmed like tokens, `textbound.TrimEnvToken`; interior Unicode-space/control/format runes fall back to `xterm-256color`, `hasBadTermChars` since `818048d`, `internal/vm/vm.go` `Interactive`). Path envs trim ASCII whitespace only (`SORTIE_SSH_KEY`,
  `SSH_AUTH_SOCK`, `MICROAGENT_CONFIG`, `XDG_STATE_HOME`, `XDG_CACHE_HOME` — a leading
  Unicode space is a distinct path, `internal/vm/vm.go` `KeyPath`/`auth`,
  `internal/cli/run.go` `microagentConfig`, `internal/session/session.go`
  `DefaultStore`); `SORTIE_BACKEND`, tokens, `TERM` and `up` flag values trim Unicode whitespace and edge invisible format runes (`6036f54`). Both token paths trim alike: `GH_TOKEN`/`GITHUB_TOKEN` and the `gh auth token` fallback output use `TrimEnvToken` (`18a2b9f`, `internal/github/github.go` `TokenCtx` — the `gh` output previously used `TrimSpace`). `MICROAGENT_CONFIG` trims ASCII-only like the other path envs (`18a2b9f`, `internal/cli/run.go` `microagentConfig`), so a Unicode-space-padded path names a distinct file and then fails the absolute/regular-file check instead of silently landing on the file past it. Blank counts as
  unset except blank `--backend=`/`--host=` (error). An unknown
  backend name (typo in `SORTIE_BACKEND`/`--backend`) fails at launch
  argument validation before the terminal check (`internal/cli/run.go`
  `run`); `MICROAGENT_CONFIG` must name a regular file, checked in
  `prepare` and by `doctor` (`checkMicroagentConfig`), so a directory
  there fails before a machine starts rather than at install time;
  relative `SORTIE_SSH_KEY`/`MICROAGENT_CONFIG` paths are likewise refused
  (absolute only, `KeyPathErr`/`checkMicroagentConfig`) since they would
  resolve against the cwd; a `TERM` containing whitespace/controls falls
  back to `xterm-256color` in `Interactive` instead of failing the pty
  request; and
  `doctor` reports the `cacheDir` resolution (relative `XDG_CACHE_HOME`
  FAILs) so its checks predict a launch exactly. The ssh
  backend host is NFC-normalized and IDNA/ASCII-folded before dialing
  (`internal/backend/ssh.go` `parseHost`: `idna.Lookup.ToASCII` for
  non-ASCII, reject invalid UTF-8), so NFD/Turkish-İ inputs cannot miss
  or mangle the `known_hosts` entry. Empty DNS labels (`a..b`, leading
  dot) are likewise refused at launch (`parseHost`, `ce2442c`) so a
  persisted session always loads back; ports are stored in canonical
  decimal form (`022`/`+22` fold to `22`, `ba997c4`). C0/C1/DEL and
  Unicode format characters (zero-width, bidi, BOM) in host or SSH
  user are refused (`hasHostControl`, `122968a`) — IDNA would silently
  strip some, collapsing two spellings onto one A-label.

Outbound network (no listener in the shipped binary):

- HTTPS to `api.github.com` and release URLs: latest-release lookup, binary
  and checksum downloads (`internal/github/github.go` `api`, `download`,
  `FetchLatest` — which shares one validated fetch via `latestRelease`/
  `LatestRelease` with `update`'s `FetchRelease`/`fetchRelease` since
  `bd1be6b`, so tag check and download cannot race two documents; both
  re-validate the tag), deploy-key create/delete (`AddDeployKey`,
  `DeleteDeployKey`).
- HTTPS poll of `https://ntfy.sh/<topic>/json` for the tailcat address
  (`internal/ntfy/ntfy.go` `poll`, `WaitAddress`).
- HTTPS Connect RPC to `api2.cursor.sh` with the grok CLI's own login token
  (`internal/backend/grok.go` `rpc`, `grokToken`, `cursorRPC`); only the
  read-only `GetBackgroundComposerInfo` and `GetPersonalEnvironmentJson`
  retry (`rpcReadOnly`/`rpcAttempts`), the mutating
  `ArchiveBackgroundComposer`, `RenameBackgroundComposer`,
  `SetPersonalEnvironmentJson`, and `AddAsyncFollowupBackgroundComposer`
  get one attempt. Mutations added after the last sync:
  `RenameBackgroundComposer` names the agent (`nameAgent`, `b0aaa55`);
  `SetPersonalEnvironmentJson` writes a boot terminal (`bootTailcat`,
  `grokenv.go`, `eaa886e`, §2.1b/§5-B3/B4) putting the tailcat boot
  block into the repo's personal environment, read back to confirm it
  landed (`deployGrokEnv`, `grokEnvJSON`, `72988aa`) before the agent
  is trusted to skip step 1, gated to a sole address-waiting launch for
  the repo (`internal/cli/run.go` `soleLaunch`, `Env.BootTailcat`); the
  agent's step 1 remains the fallback and `flock` serializes the two
  paths (`internal/backend/cloud.go` `tailcatBlock`);
  `AddAsyncFollowupBackgroundComposer` reopens a finished agent's turn
  (`Resume`, `72988aa`, §2.1b/§5-B3/B4, §6).
  `Release` reconciles first (40ab044, narrowed `0561cd3`): it reads
  status, skips the archive only when the agent is proven stopped, and
  archives only a proven live agent; an unreadable (`Unknown`) status
  fails closed and keeps the session for retry instead of archiving
  blind (`internal/backend/grok.go` `Release`, `Status` — unrecognized
  provider statuses map to `Unknown`, never `Stopped`, `c162fff`).
- SSH over TCP to a user server, host key verified against
  `~/.ssh/known_hosts` (`internal/vm/vm.go` `dialSSH`, `knownHosts`).
  Both dial paths prefer hybrid post-quantum ML-KEM-768/X25519
  (`sshKeyExchanges`, `96df260`; `internal/vm/kex_test.go`; classical
  exchanges follow as fallback, so harvest-now-decrypt-later resistance
  degrades to peer capability rather than failing closed).
- SSH over an in-process tailcat/WireGuard tunnel to a cloud VM
  (`internal/vm/vm.go` `dialTailcat`).
- SSH agent over the `SSH_AUTH_SOCK` unix socket (`internal/vm/vm.go`
  `auth`).

Local process execution (argv form, no shell; `git`/`gh`/`grok`/cat-file
via `internal/execctx` `Command` — on unix the child gets its own
process group and cancel SIGKILLs the group, `05f69a2`; since
`cabcfbb` the agy `tmux` client calls run through it too (the tmux
server daemonizes, the client does not outlive its timeout)):

- `git` for repo checks and `pull` fetches
  (`internal/gitrepo/gitrepo.go` `GitCtx`; `internal/cli/cmds.go` `pull`) —
  every local `git`/`gh`/`grok` call runs through `internal/execctx`
  (Unix: child in its own process group, cancel SIGKILLs the group;
  Windows: child-only kill, 05f69a2). Every git call pins repo-local
  config via `-c` (`safeGitConfig` / exported `SafeConfigArgs`,
  `12ba10b`; `SafeConfigArgs` exported for the `cat-file` caller in
  `internal/cli/cmds.go` `localObjectsCtx`): `core.fsmonitor=false`,
  `core.pager=cat`, `core.hooksPath=<os.DevNull>`,
  `core.sshCommand=ssh -oBatchMode=yes`, `credential.helper=` cleared,
  `protocol.allow=user`, `diff.external=` cleared,
  `core.attributesFile=<os.DevNull> (platform null device, `9c4e730`)` — and, since `ea53739`, per-driver
  concrete `-c` overrides enumerated from the repo's local-scope config
  (`driverOverrides`: `filter.<name>.clean`/`smudge`→`cat`,
  `filter.<name>.process`→empty, `diff.<name>.textconv`→`cat`,
  `diff.<name>.command`→empty, `merge.<name>.driver`→empty; a wildcard
  `-c filter.*.clean=` does not win in git ≥2.43, global/system LFS
  unaffected; override keys keep the listing's exact subsection case
  (`23affbd`: git folds section/variable names but not subsections, so a
  lowercased override missed `filter.EvilDrv.clean` entirely) with
  ASCII-only family/env folding (`asciiEqualFold`/`asciiUpper`, no
  Unicode fold inventing a Turkish-İ/ß match), with
  `GIT_CONFIG_COUNT`/`KEY_*`/`VALUE_*`/`PARAMETERS`
  env stripped (`sanitizedGitEnv`) so an env-only driver cannot escape
  enumeration — a cloned repo's `.git/config` cannot execute
  a command when the operator merely inspects it. Driver enumeration is
  skipped only for the narrow driver-free subcommands that never invoke
  a driver (`rev-parse`/`rev-list`/`config`/`remote`/`for-each-ref`/
  `cat-file`, `driverFreeSubcommand`/`gitSubcommand`, `f76f245`);
  `status`/`diff`/`add`/`log`/anything unknown pays the listing
  (fail-safe). The `cat-file` caller keeps only the static prefix (it
  executes no drivers). The agy `tmux` launch used to be the deliberate exception to
  `execctx` (plain `exec.CommandContext`); since `cabcfbb` both it
  and `tmux()` run through `execctx.Command` under `tmuxTimeout`
  with `WaitDelay=5s` (`tmuxWaitDelay`) bounding pipe-held exits —
  group-kill reaps the client and any helper it spawned, while the
  daemonized tmux server itself is untouched (`internal/backend/agy.go`).
  Driver names containing `=` (`filter.a=b.clean`) cannot ride a `-c`
  override (git splits at the first `=`), so `driverOverrides` pins
  those via the `GIT_CONFIG_COUNT`/`KEY_*`/`VALUE_*` env tier instead
  (`c231860`); `scripts/sortie-git-safe.sh` mirrors it, enumerating pins
  into an `mktemp` file (never a predictable `/tmp` name) applied by
  direct assignment, never `eval`.
- `gh auth token` as token fallback (`internal/github/github.go` `TokenCtx`).
- `grok cloud send` (`internal/backend/grok.go` `launch`), `tmux`/`agy`
  (`internal/backend/agy.go` `launch`, `tmux`). `scripts/sortie-git-safe.sh`
  (operator-invoked, not called by the binary) runs the same
  `safeGitConfig` pins plus per-driver enumeration for interactive git
  in a checkout (`53ceb41`).
- Test-only loopback SSH server (`internal/sshtest/sshtest.go`, imported
  only by `*_test.go`; not in the shipped binary's import graph).

Local file parsing (all trusted as the operator's own files):

- Session JSON files (`internal/session/session.go` `Load`/`List`,
  rejecting non-UTF-8 files and invisible/bidi/format characters).
  `List` now isolates a corrupt file: it skips it, names it in a
  joined error, and returns survivors (`11b973f`); `ls` warns and
  lists, `Resolve` by repo ignores it, `rm --all` fails closed.
  For a `Running` session `ls` also refreshes the installed gauntlet/
  microagent versions from the machine (`refreshVersions`, 20 s bound;
  exactly two `gauntlet <v>`/`microagent <v>` lines via `releaseTag`,
  saved only through `Store.Save`'s `validVersion` gate,
  `internal/cli/cmds.go`, `internal/session/session.go`, `8cb0a0f`) — a
  compromised machine can thus write only version-shaped strings into
  the session file, never args or paths.
- Microagent config, read verbatim and uploaded (`internal/cli/run.go`
  `install`).
- SSH private key `~/.ssh/id_ed25519` (or `SORTIE_SSH_KEY`); its public half
  is derived from it in a single load (`internal/vm/vm.go` `KeyPath`,
  `FileKeyPubAndErr`, `readCappedKey`/`OpenNoFollowRegular`, `auth`; `internal/cli/run.go`
  `prepare`, `internal/cli/doctor.go` `doctor`) — since cd9fc5d the
  sibling `.pub` is never read for launch (a mismatched `.pub` can no
  longer provision a VM authorizing a key the client never offers);
  `doctor` reads it only to warn when it disagrees with the derived
  half (c9ca080 folded `doctor`'s two loads into one
  `FileKeyPubAndErr` call).
- `~/.grok/auth.json`, `~/.grok/trusted_folders.toml`
  (`internal/backend/grok.go`); agy `settings.json`
  (`internal/backend/agy.go` `trustAgyWorkspace`).
- Release cache under the user cache dir, created 0700 since `53ceb41`
  (`internal/github/github.go` `fetchRelease`; `internal/cli/cli.go`
  `cacheDir`) — the tree holds binaries `update`/launch execute.
  Stranded publisher temps in state/cache/repo dirs are swept past
  `StaleTempMaxAge` by `textbound.PruneStaleTemps` (`internal/textbound/prune.go`,
  `a8bb637`; `pull` passes `2*pullTimeout`), regular files only.
- `build.zig.zon` `minimum_zig_version`, parsed on the machine by `sed`
  (`internal/remote/setup.sh`).

Remote execution surface (commands the client sends to the machine's login
shell — bash or zsh — via `internal/vm/vm.go` `RunCtx`/`OutputCtx`/
`UploadCtx`/`UploadVerifiedCtx`/`Interactive` — there are no ctx-less
`Run`/`Output`/`Upload`/`UploadVerified` wrappers; every call carries a
ctx, and `OutputCtx`/`UploadCtx` additionally bound themselves at
`runCtxTimeout` (2 min) with captured output capped at 32 MiB,
cancelling a `RunCtx` closes the SSH connection):

- Uploads (`UploadCtx`, `UploadVerifiedCtx`), `setup.sh` and `run.sh` driven by a
  per-session rendered `vars` file sourced by bash
  (`internal/remote/remote.go` `Render`; scripts in `internal/remote/`).
- `attach`, `logs`, `ssh` (user words joined into one remote shell command,
  `internal/cli/cmds.go` `ssh`), `status`/`wait` probes, `pull` bundle
  creation, `rm` drain/wipe (`internal/cli/cmds.go`).

Build/release surface: tag push builds and publishes binaries plus
`checksums.txt` (now covering every asset — `LICENSE`,
`THIRD-PARTY-LICENSES.txt`, the SBOM, and the binaries — not only the
binaries, c0f9af2, `Makefile` `release`) and a CycloneDX SBOM
(`sortie_X.Y.Z.cdx.json`, `scripts/make-sbom.py` from
`go list -deps` + `go.sum`, no network/timestamp; since `1803b83` the
`go list` env is rebuilt, not inherited — `GOFLAGS=-mod=readonly` plus
only a caller-supplied `-tags=` preserved verbatim, `GOWORK=off`/
`GOENV=off` pinned, so ambient tags/flags cannot widen or narrow the
inventory past the shipped set, `compiled_modules` in
`scripts/make-sbom.py`) with `contents: write`.
Binaries build as PIE (`-buildmode=pie`); module fetching is pinned
(`GOPROXY=https://proxy.golang.org` with no `direct` fallback, `GOSUMDB=sum.golang.org`,
empty `GOPRIVATE`/`GONOPROXY`/`GONOSUMDB`/`GOEXPERIMENT`/`GOINSECURE`,
`GOFLAGS=-mod=readonly`, `GOOS`/`GOARCH` pinned to host, `GOAMD64`/
`GOARM64`/`GODEBUG`/`GOFIPS140` emptied (toolchain defaults), `GOWORK=off`
(ambient/parent `go.work` cannot add `use`/`replace` the committed
`go.mod` lacks), `SOURCE_DATE_EPOCH` honored-if-set else `0`, `VERSION`/
`LDFLAGS` command-line only — ambient values cannot redo flags or
cross-compile `make build`, `c99ccba`, `Makefile` header). `make check`
now fails on vet/go-fix/shellcheck/`mod-tidy` failure (formerly masked by the
timing echo) — since `ee4b0ef` the lint/tool and python-gate steps run in
parallel batches with output buffered per step (`gate_run`/`gate_wait`,
`Makefile`), printed in fixed step order, and any step failure still
fails the gate before the next batch (`4560b96`: timings on
`time.monotonic()`, never `date +%s` wall deltas) — requires `git`+`python3`, and runs
`scripts/check_changelog.py` (`262f795`: missing or content-free
CHANGELOG section fails the tag). Publish is atomic
and asset-checked (87dd23a; verified-upload ordering `b281bc6`): the workflow asserts the exact asset set
`update` expects (all four binaries, `checksums.txt`, `LICENSE`,
`THIRD-PARTY-LICENSES.txt`, the SBOM) before publishing, creates a
missing release as a draft, hides an already-published release back to
a draft (`upload --clobber` deletes each asset before re-uploading it,
so a mid-upload failure previously left live assets torn), uploads the
explicit eight-asset list (`$assets`, no `dist/sortie_*` glob —
the glob double-shipped the SBOM and would ship strays), reads the
uploaded asset set back (`gh release view --json assets`) and compares
it exactly, and only then writes title/notes and undrafts — so
`update` never sees `checksums.txt` and a binary from different uploads,
nor new notes over old assets (`.github/workflows/release.yml` Publish
step; ordering pinned by `internal/github/release_workflow_test.go`).
Since `5d58867` the `build` step also runs `sha256sum -c checksums.txt`
over the freshly built assets (a truncated/stale checksum list fails
the release before publish) and emits base64 SLSA subjects (the four
binaries, SBOM, LICENSE, THIRD-PARTY, `checksums.txt`) to a downstream
`provenance` job that publishes SLSA provenance for every asset except
the provenance file itself; `Makefile` `release` now fails when a
module has no license file instead of writing a placeholder line
(`Makefile` `release`). The client still verifies none of the
provenance (T1). `make check` runs
gofmt, vet, `go fix -diff`, shellcheck, workflow-shell (`scripts/check_workflow_shell.py` shellchecks `run:` blocks and now every job's `timeout-minutes` (`_jobs_without_timeout`, `3507ab9`; both workflow files globbed, `.yml` and `.yaml`), `af103ae`), a Python compile check, uncached tests, the SBOM
LF test, and the changelog self-check (`scripts/check_changelog.py`
 on the latest `## X.Y.Z` section in CHANGELOG.md, derived in the
 target since `4bb6342` — was a hardcoded `0.1.1`), 262f795) (c0f9af2, 40efdea); since c99ccba each gate step's
failure propagates (a step can no longer be masked by its timing echo)
and the build env is pinned (`GOOS`/`GOARCH` to host, `GOEXPERIMENT`/
`GOINSECURE` emptied, `VERSION`/`LDFLAGS` command-line only — `Makefile`
header); since 262f795 the release workflow also refuses a tag whose
CHANGELOG section is missing or has only headings (non-empty means at
least one content line, `scripts/check_changelog.py`); the race detector
moved out of the per-push gate (it re-ran the whole suite at ~3x cost) to
the nightly scheduled race job and `make release`, which run it on the
schedule and at publish time
(`cron: "23 4 * * *"` on main, `.github/workflows/ci.yml` `race` job —
no path filter) via `make race` itself (`-race -count=1`, 87dd23a, so
local and nightly run the identical uncached target) and `make cross` for the release matrix. CI runs on
`ubuntu-24.04` + `macos-15` with `contents: read`
(`.github/workflows/ci.yml`; per-OS test-output artifact plus a
race-output artifact, each `if-no-files-found: error`, retained 7
days, `62833eb` — a missing artifact is now an error, not a warning
past a silently unrun suite, 87dd23a);
`.github/dependabot.yml` watches `github-actions` and `gomod` weekly
(open-PR limit 5 each) so the SHA pins and Go module pins (CVE fixes in
`x/crypto`/`x/net`/tailcat) do not rot. Exact-SHA action pins are
unchanged; the release write token is now publish-job-scoped (`22a5ec2`,
workflow `contents: read`), and tracked build outputs (a committed
Windows binary, `__pycache__`) were untracked with an ignore rule.

### 2.1b Surfaces added since the 2026-12-07 sync (0.3.0-0.10)

- **Grok per-repo boot environment (`eaa886e`).** On a sole launch
  (`BootTailcat`, `internal/cli/run.go` `soleLaunch`: no other
  addressless same-repo/same-backend session younger than
  `backend.BootWindow()` — `AddressTimeout` (10 min) + 5 min, one home
  since `fdf7554`; the cli-local `bootWindow` literal was deleted so
  the two bounds cannot drift — with a zero `Created` treated as
  crashed, never pending forever), provisioning writes a boot terminal
  `sortie-tailcat` into the repo's *personal* Grok environment via
  `GetPersonalEnvironmentJson`/`SetPersonalEnvironmentJson`
  (`internal/backend/grokenv.go` `bootTailcat`, `deployGrokEnv`): the
  base64-encoded `tailcatBlock` (`internal/backend/cloud.go`), run at VM
  boot before the agent acts, plus a no-op `true # sortie` start
  command if none exists. It restores the prior environment after the
  address arrives or the launch fails (also dropping a boot terminal a
  crashed launch left); a failed restore only warns and "rerun a launch
  to clean it" (`grokEnvTimeout` 1 min, `context.WithoutCancel`). The
  block is `flock`-serialized (`flock -w 120` on
  `/tmp/sortie-tailcat-<topic>.lock`) so the boot terminal and the agent's
  step 1 converge instead of racing. A failed boot write degrades to
  the agent-run block (warning only, `internal/backend/grok.go`
  `Provision`). This is a persistent, provider-side write beyond the
  one-shot prompt: it outlives the launch until restored, and applies
  to every VM that repo creates while present.
- **Finished-agent resume (`72988aa`).** `Status` maps `_FINISHED` to
  the new `Finished` state (`internal/backend/grok.go` `Status`); while
  the remote run still reports `running`, `status`/`wait` call
  `Resume` once (`AddAsyncFollowupBackgroundComposer`, fixed
  `holdFollowup` text) and `attach` re-checks every 2 min
  (`resumeEvery`, `internal/cli/cmds.go` `resumeAgent`, `canResume`;
  all under `probeTimeout` 1 min). `Resume` acts only on `Finished`
  never on `Unknown` so a provider outage cannot manufacture follow-ups.
  Since `fdf7554` the address wait's `alive` probe also re-opens a
  `Finished` agent exactly once instead of failing the launch, and
  `Status` maps `_QUEUED` to `Running` and `_PAUSED` to `Stopped`
  (previously `Unknown`, which would block `Release` forever on a
  queued agent). Since `9f4bd20` interactive `ssh` (both the no-command
  shell and a terminal command) runs the same hold loop as `attach`
  (`resumeWhile`, `internal/cli/cmds.go` `ssh`, `resumeWhile`); a piped
  `ssh` command does not.
- **Installed-version probes in `ls` (`8cb0a0f`).** `ls` dials each
  running machine (20s `versionProbeTimeout`, worker pool as before),
  runs `<dir>/bin/gauntlet --version && <dir>/bin/microagent --version`,
  requires exactly two `name version` lines (`releaseTag`), and saves
  the pair (`GauntletVersion`/`MicroagentVersion`, shape-checked by
  `validVersion` on save) for display; a silent machine keeps the
  recorded pair. `SortieVersion` is recorded at launch
  (`internal/cli/run.go` `prepare`).
- **Pre-launch flag refusals (`8cb0a0f`, `bc5100a`).** A leading dashed
  subcommand gauntlet has no flag for (`--rm`, `-status`, etc.,
  `dashedCommands`/`dashedCommand`, `internal/cli/cli.go`) is a usage
  error, and an `--rvm-` flag within Levenshtein distance 2 of a real one
  (`rvmFlags`, `rvmTypoDistance`, `nearRvmFlag`) or any unknown
  `--rvm-` flag is refused naming the nearest match, before a machine
  starts or dependencies install. Availability/operator-error surface,
  not a trust boundary: gauntlet still sees every other flag verbatim.
- **Cloud checkout git settings (`82cfd99`, `03eb3ba`).** `run.sh`
  exports `GIT_SSH_COMMAND` with the checkout's `core.sshCommand` under
  `umask 077` so gauntlet's pushes use the deploy key
  (`internal/remote/run.sh`); `setup.sh` sets `commit.gpgsign false` and
  `tag.gpgsign false` repo-locally because cloud VMs sign with the
  provider's global key, which would attribute the operator's commits
  to the provider (`internal/remote/setup.sh`, `03eb3ba`). Both are
  repo-content-adjacent writes on the machine (T3 class), not new
  secrets: `GIT_SSH_COMMAND` names the already-uploaded deploy key.
- **Stale-temp sweeps (`a8bb637`, `c4833c0`).**
  `textbound.PruneStaleTempsAt` (`internal/textbound/prune.go`: regular
  files directly in the named dir only, `Lstat`-judged, mtime older
  than the bound; best-effort) sweeps kill-stranded temps beside their
  creators: release `.download-*` (1h, `internal/github/github.go`),
  session `ID.*.tmp` (1h, `internal/session/session.go`), `rm` log
  temps (1h, `internal/cli/cmds.go` `saveRunLog`, `internal/cli/cmds.go` `saveRunLog`),
  `pull` bundles `sortie-*.bundle` (2x`pullTimeout`, 30 min,
  `internal/cli/cmds.go` `pull`). `At` takes the caller's clock
  (`App.Now`, `c4833c0`) so simulator replays decide staleness
  deterministically; a zero clock falls back to wall time.
- **Release-cache permissions (`53ceb41`).** The release cache tree
  (`cacheDir/releases/<repo>/<tag>/`) is created 0700
  (`internal/github/github.go` `fetchRelease`), like the session store:
  it holds binaries `update`/launch execute. (Pre-existing 0755 trees
  are not tightened in place; the mode applies to newly created dirs.)
- **`scripts/sortie-git-safe.sh` (`53ceb41`).** The hardened `git` prefix
  (§6) shipped as an operator-runnable wrapper for interactive git in a
  crafted checkout: same `-c` pins plus per-driver pins enumerated from
  the repo the caller's leading `-C` (or cwd) selects, `GIT_CONFIG_*`
  env stripped. It covers only invocations through the wrapper; plain
  `git` in the checkout remains the operator's explicit risk (§7).
- **Synced remote uploads and run markers (`6985702`).** `UploadCtx`'s
  remote command is now stage + chmod + `sync` + rename + `sync`
  (`uploadCmd`, `internal/vm/vm.go`), so an acked install (deploy key,
  microagent config, binaries) cannot roll back to absent/short on a VM
  crash. `run.sh` `sync`s the one-shot `running` claim before starting
  gauntlet (loud but proceeding on sync failure), records `exit-code`
  via temp + `sync` + rename + `sync`, and `sync`s the cloud release
  touch (`internal/remote/run.sh`); the client likewise `sync`s the
  `~/.sortie-connected` touch on first cloud connect and the cloud wipe's
  release touch (`internal/cli/run.go` `start`, rollback wipe). Crash
  durability, not a new boundary.
- **Permanent ntfy poll surfacing; Retry-After on any 5xx (`b7c6c50`).**
  `WaitAddress` returns a coded permanent poll status (400/401/403/404
  from a custom server) at once instead of polling to the full address
  timeout, and `poll` captures `Retry-After` on 429 or any 5xx (was
  429/503 only) (`internal/ntfy/ntfy.go` `WaitAddress`, `poll`).
- **Parallel gate batches; monotonic timings (`ee4b0ef`, `4560b96`).**
  `make check` runs its lint/tool steps and its python-gate steps as
  parallel batches (`gate_run`/`gate_wait`, `Makefile`): each step runs
  to completion with output buffered to its own file under a scratch
  gate dir, prints in fixed step order, and any failure fails the
  gate before the next batch — a pass still means every check passed,
  and batch members share no output path and write nothing the others
  read (all read-only diff/lint modes). `make cross` likewise runs
  its five targets concurrently, each to its own scratch binary and
  buffered log. Gate/step timings use Python `time.monotonic()`
  integer seconds (`4560b96`): a `date +%s` wall delta goes negative
  or inflates across a clock step (NTP/manual adjustment), which is
  cosmetic for a local log line but must never be mistaken for a
  security signal; monotonic readings cannot be moved by a
  wall-clock step. The gate comments' "wall time" wording now names
  the monotonic reading. Residual (accepted): `make release` still
  builds to shared `dist/` paths, so two concurrent releases would
  collide there; single-invocation use is the assumption (`Makefile`
  `release`/`cross` comments).
- **Workflow timeout gate; pinned shellcheck fallback (`3507ab9`).**
  `scripts/check_workflow_shell.py` now also fails any job with no
  job-level `timeout-minutes:` (`_jobs_without_timeout`: a plain
  two-space job id, a four-space `timeout-minutes:` counts, a nested
  one under `strategy:` does not, comment lines never count) — every
  job in `.github/workflows/ci.yml` (15m) and `release.yml` (20m,
  including its provenance job) carries one, so a hung job cannot run
  to the 6h GitHub default and hold the release concurrency group or
  burn runner minutes unbounded. The default file glob now covers
  both workflow extensions. The shellcheck flag-drift check
  (`_assert_flags_match_makefile`) now fails when `Makefile` is
  unreadable instead of silently returning — running the script
  outside the checkout root previously dropped the drift assertion.
  Both workflows pin the shellcheck fallback install
  (`shellcheck=0.9.0-1`) so a runner image without shellcheck gets
  the same version CI asserts against, not whatever the distro
  offers that day.
- **Fresh grok-env nonce on every deploy (`4560b96`).** The
  whitespace-only mark appended in `deployOneGrokEnv`
  (`grokEnvMark`, `internal/backend/grokenv.go`) is a process counter
  plus 8 `crypto/rand` bytes (bits rendered space/tab), new on every
  call. The old `UnixNano` wall-clock stamp repeats after a backward
  clock step or under a replayed fixed `App.Now` (simulator), and
  Grok drops a write whose text matches an earlier version — the boot
  terminal would never deploy and the VM would boot without tailcat.
  No secret value: the mark only makes each environment write differ.
- **Bounded deploy-key paging; pull fsync skip; env-strip fast path
  (`cb8c2c3`).** `listDeployKeys` (`internal/github/github.go`) pages
  `per_page=100` to at most `deployKeyMaxPages` (100 pages / 10k keys)
  and fails past that instead of paging a hostile/malformed list
  forever; a `match` predicate consulted per page stops the scan on
  the page holding the wanted key (`FindDeployKey` passes
  `sameDeployKey`), and a final full page is proven by one peek page
  so exactly-max-keys is not a false overflow. `syncFetchedRefs`
  (`internal/cli/cmds.go`) records already-fsynced paths in `synced`
  and skips them on the re-walk (a renamed-in pack is a new path, so
  never skipped wrongly) — same durability, half the fsync cost on
  the largest files in the repo. `sanitizedGitEnv`
  (`internal/gitrepo/gitrepo.go`) and `sanitizedConfigEnv`
  (`internal/session/session.go`) return the environ copy unchanged
  when no `GIT_CONFIG_*` key is present (ASCII-fold compare via
  `asciiFoldEq`/`asciiFoldEqEnv`, no second filtered allocation);
  the strip path is byte-identical to before.
  `TestUploadFailsWithoutSync` pins the upload sync contract the
  perf pass must not regress. Perf only — no boundary, input class,
  or ranking changed.
- **Dead test residue removed (`1d4f56c`).** Blank assignments that
  silenced `go vet` dropped-test findings removed; no production
  behavior change, recorded so the commit range stays explainable.
- **Help/doctor wording (`ab184eb`).** `--help CMD extra` and
  `help x y` both name `help` in the usage error (`help expects at
  most one command`, `internal/cli/cli.go` dispatch), and a
  `doctor` gauntlet-flag operand gets the near-miss hint or the
  `(see sortie doctor --help)` pointer (`internal/cli/doctor.go`)
  — the error still names the problem, never echoes the operand value
  (which may carry personal data pasted by mistake). No surface change.
- **Session workdir pinned to provisioned shapes (`eabde34`).** Two
  layers, because the path crosses a trust boundary twice. Client:
  `validate` (`internal/session/session.go`) rejects any present
  `Workdir` that is not exactly backend-shaped — `grok` `/workspace`,
  `agy`/`ssh` `~/.sortie/<id>/<repo-name>` from the file's own ID/repo
  (the same derivation `backend.Workdir` provisions,
  `internal/backend/backend.go` `Workdir`) — covering `/`, `~`,
  `~/.sortie/<id>` (no repo), nested `.../<repo>/extra`, a sibling
  session's checkout, and cross-backend shapes
  (`internal/session/workdir_validate_test.go`). Empty stays loadable
  (minimal legacy files). Remote: `setup.sh` sources the per-session
  `vars` file (`internal/remote/remote.go` `Render` `WORKDIR`, uploaded
  by `install`, `internal/cli/run.go`) and later `rm -rf "$WORKDIR"`
  before publishing a fresh clone; it now refuses (`refusing unsafe
  WORKDIR`) anything but `/workspace` or `$HOME/.sortie/$ID/*` before
  that `rm` (`internal/remote/setup.sh`). The remote guard is a
  prefix check, not the client's exact pin — `$HOME/.sortie/$ID/*` admits
  e.g. `~/.sortie/<id>/other-repo` or a deeper path (and, on a grok VM,
  `/workspace` regardless of session) — so it bounds the destructive
  `rm` to the session tree/workspace but does not alone prove the
  checkout is this session's. A same-user crafted file can still be
  internally consistent and wrong (T9 residual); the pin removes the
  broad-path / sibling-target class. No shell test names the remote
  guard; the client pin is unit-tested.
- **Windows self-update refused up front (`43c96b0`).** `update`
  (`internal/cli/update.go` `update`) returns `self-update is not
  supported on Windows` when `GOOS=windows` and `--check` is not set,
  before `TokenCtx`, `LatestRelease`, and `FetchRelease` — previously
  the refusal happened only in `replaceFileAt` after an API check and
  a download attempt for a Windows asset that never ships (Windows is
  compile-only; `replaceFileAt`'s guard remains as defense in depth).
  `update --check`/`-c` stays available on Windows (reads only the
  latest tag). Same commit corrects the declared Python floor to
  3.10 in `Makefile` check/release and `CONTRIBUTING.md` (gate scripts
  use `list[str]`/`dict[str]` annotations evaluated at definition
  time) — build-surface accuracy, no runtime boundary change.

### 2.1c Surfaces added by launch profiles and the sortie rename (0.13.0)

- **Script profiles (`internal/cli/profile.go`, `internal/remote/launch.sh`).**
  Any profile but gauntlet and shell uploads `vars` (0600), `launch.sh`
  (0700), the profile script (0700), and the optional env file (0600) over
  SSH into `~/.sortie/<id>`, then runs `bash launch.sh`, which starts the
  profile in tmux session `sortie-<id>` with the same one-shot `running`
  guard and atomic `exit-code` as `run.sh`. Profile arguments and `IMAGE`
  reach the machine only through `vars`, each value through `remote.Quote`
  (`internal/remote/remote.go` `Render`). Built-in scripts are embedded
  (`ProfileScript`); `bench` is Python, the rest bash. No gauntlet checkout,
  deploy key, or microagent config is made for these profiles; session
  validation refuses checkout or deploy-key fields on them
  (`internal/session/session.go`).
- **`--profile-file` (local file to remote code execution, by design).** Read
  through `textbound.OpenNoFollowRegular`, capped at 1 MiB
  (`maxProfileFileBytes`), must start with `#!`, then runs as the remote
  user. Same trust as typing the commands into `sortie ssh`.
- **`--env-file` (secrets).** Same no-follow, capped read; `checkEnvFile`
  refuses NUL/CR and any non-comment line that is not `NAME=VALUE` with a
  shell variable name, and its errors name the line number, never a value.
  Uploaded 0600 over SSH like the microagent config; `launch.sh` exports
  the lines in a subshell (keys cannot shadow its own variables) or passes
  the file path, not the values, to `docker run --env-file`. Values never
  reach argv, the cloud prompt, or a log line from sortie; what the profile
  does with them is the profile's business (`bench` passes the Geekbench
  key on argv to `geekbench6 --unlock`, documented in its header).
- **`--image` (container).** Validated against `session.ValidImage`
  (`^[A-Za-z0-9][A-Za-z0-9._/:@+-]{0,254}$`), then pulled by the machine's
  docker and run `--privileged --network host` with the session dir
  mounted, falling back to `sudo -n docker`. A privileged container is root
  on the machine: on a cloud VM that is the disposable VM, on the ssh
  backend it is the operator's own server. Image trust (registry, tag vs
  digest) is the operator's choice; sortie pins nothing here.
- **Pinned downloads in built-in profiles.** `k3s`, `k0s`, and `nomad`
  fetch one binary over `curl --proto '=https' --proto-redir '=https'
  --tlsv1.2` and check a SHA-256 constant taken from the vendor's checksum
  file before running it as root via `sudo`; `bench` checks Geekbench
  6.7.1 against a SHA-256 computed at first download (Primate Labs
  publishes none). Each script records its source in comments.
- **Rename.** State moved to `sortie` under `XDG_STATE_HOME` /
  `~/.local/state`, remote work to `~/.sortie`, env vars to `SORTIE_*`,
  ntfy topics to `sortie-` + 32 hex (`ntfy.TopicPrefix`; `ValidTopic` and
  `validPromptTopic` derive their offsets from it). sortie does not read
  rvm-gauntlet state, so no old-format file crosses into the new store.

### 2.2 Inputs that arrive from outside a trust boundary

- ntfy message body `tailcat=<address>`: unauthenticated, matched by regex
  (`internal/ntfy/ntfy.go` `addrRe`, topic `PathEscape`d into one path
  segment in `poll`); conflicting addresses in one poll refused promptly (`ErrConflict`). See T2.
  Poll redirects are held to the initial host (cross-host refused, https
  downgrade refused, `pollClient` in `internal/ntfy/ntfy.go`, 2b03014 —
  mirroring `apiClient`/`rpcClient` for the token-carrying clients), so a
  ntfy-side redirect cannot bounce the poll at an internal/metadata host.
  Non-200 polls surface a 512-byte body snippet (`textbound.ReadSnippet` +
  `textbound.TruncateBytes`, rune-safe, `internal/ntfy/ntfy.go` `poll`).
  The ntfy base and topic spliced unquoted into the prompt's shell block
  are validated before use (`validPromptBase`: absolute https URL, no
  userinfo/query/fragment or shell metacharacters, http only to
  loopback for tests; `validPromptTopic`: `sortie-` + `[A-Za-z0-9-]`,
  `internal/backend/cloud.go`, `578cf5f`) — the production base/topic
  shapes already satisfied this, so the gate bounds a future
  config-driven base or direct caller instead of fixing a live path.
- GitHub API JSON (release tag, asset names/URLs, deploy-key ID):
  `internal/github/github.go` `FetchLatest`, `AddDeployKey`. A missing
  `tag_name` is now an error (`FetchLatest`, `LatestTag`) instead of
  deriving asset names from an empty tag. `FetchLatest` additionally
  confines the tag to a single safe path component before any
  `filepath.Join` under the release cache (`validReleaseTag`: 1–64 chars
  of `[A-Za-z0-9._-]`, no leading dot/dash, no `..`; 2eac05c) —
  `LatestTag` and `LatestRelease` (the `update` path) validate the tag
  in `latestRelease` before it reaches version comparison or any cache
  join; `FetchRelease`/`fetchRelease` re-validate the shared document
  (`bd1be6b`, `internal/github/github.go` `latestRelease`).
  Release-tag ordering for the cache prune is numeric
  (`version.Compare` over `version.Parse` parts, `319b3d2`;
  no `compareReleaseTag` wrapper exists), so `0.10`
  sorts after `0.9`; a fuzz target pins the parser (`FuzzReleaseTag`).
  The checksums file's leading UTF-8 BOM is stripped before parsing
  (`checksumFor`, 48e765f) so a BOM'd first line cannot hide an asset.
  Every `/repos/` path is built from `repoEscaped` (`578cf5f`,
  `internal/github/github.go` `repoEscaped`): exactly one slash joining
  two segments of `[A-Za-z0-9._-]`, no `.`/`..`, each `PathEscape`d —
  a repo string carrying `../`, `?`, `#`, `%2f` or a newline fails
  closed instead of escaping the intended endpoint. API JSON decode is
  capped at 4 MiB (`io.LimitReader` in `api`, `578cf5f`). Since
  `aa83770` the token-carrying API client also refuses redirects to a
  different host or an https-to-http downgrade (`apiClient` in
  `internal/github/github.go`, blocked hops fail permanently, never
  retried) — the token cannot follow a redirect off `api.github.com`;
  the tokenless asset downloads already held that stance (`assetClient`).
  Only the binary/checksum assets
  actually downloaded are host-checked — an unrelated asset on another
  host no longer fails the fetch. Asset URLs from
  the API response are fetched only over HTTPS to GitHub hosts
  (`urlAllowed` → `safeParsedDownloadURL`, `trustedDownloadURL` as the
  loopback-test carve-out only — `trustedURL`/`safeDownloadURL` were
  deleted in `50c6b91` and must not be cited); a URL to any
  other host is refused before dialing. Every `/repos/` API path is
  built from `repoEscaped` (owner/name validated to bare segments and
  `PathEscape`d, `578cf5f`), so a repo string carrying `../`, `?`, `#`,
  `%2f` or a newline cannot escape the intended GitHub endpoint.
  Non-2xx responses are typed
  `statusError` (numeric `Code` matched with `errors.As`, bodies through
  `textbound.TruncateBytes`); `DeleteDeployKey` treats only a 404 code as
  already-gone, not a body mentioning "404 Not Found", and retries
  transient delete failures (idempotent by key id, d523775,
  `retrySafeDelete`). Requests pin
  `X-GitHub-Api-Version: 2022-11-28` and JSON `Content-Type` (`api`).
- Grok RPC status JSON, and `grok cloud send` stdout's last line parsed for
  `bcId` from the raw output (`textbound.LastLine` strips CR/ANSI before
  JSON parse; `textbound.Snippet` is display-only — its U+FFFD for CR
  would glue onto a CRLF/ANSI-wrapped final line and fail the parse,
  48e765f, `internal/backend/grok.go` `launch`, `rpc`, `Status`).
  `GetPersonalEnvironmentJson` readback confirms the boot-terminal write
  landed (`internal/backend/grokenv.go` `grokEnvJSON`, `deployGrokEnv`,
  `72988aa`) before the agent is trusted to skip step 1.
- Grok RPC reads added since the sync: `GetPersonalEnvironmentJson`
  returns the repo's stored environment JSON, parsed leniently into raw
  terminal objects (`withBootTerminal` in `internal/backend/grokenv.go`:
  non-object JSON or a non-list `terminals` fails the boot write closed;
  unrelated keys/terminals are preserved verbatim as `json.RawMessage`
  and re-marshalled) provider-controlled text the client rewrites and
  writes back; `RenameBackgroundComposer`/`AddAsyncFollowupBackgroundComposer`
  are write-only from here (no response body parsed beyond the 4 MiB
  decode cap in `rpc`). `Finished` is string-matched off
  `GetBackgroundComposerInfo` (`_FINISHED` suffix, `internal/backend/grok.go`
  `Status`) before `Resume` can act on it.
- Grok TOML trust entry: written with a TOML-correct quoted key (`tomlQuote`, 4d2281e — Go `%q` emitted `\xHH`/`\v` forms TOML rejects, which would corrupt the whole `trusted_folders.toml`), read back via `tomlUnquote` (tolerates legacy `%q` escapes); agy settings round-trip preserves unrelated numbers byte-exact (`UseNumber`, 4d2281e). Also: `textbound.SingleLine` (96df260) renders terminal-facing hostile text (tags, versions, remote errors) as one safe line — `internal/textbound/textbound.go` `SingleLine`, `internal/cli/cli.go` `step`.
- agy CLI log (`--log-file`) scraped for `RESOURCE_EXHAUSTED` / `Failed to send message`
  (`internal/backend/agy.go` `Status`, `agyLog`); the TUI redraws over pane errors.
- Remote command output the client parses: exit-code file (parsed as an
  integer in `wait`, `internal/cli/cmds.go` — non-numeric or out-of-range
  values are refused rather than returned as the process exit status:
  `256` would truncate to success `0` in `os.Exit`, f673366), the
  `ssh` command's remote exit status (bounded to 0–255 on both the
  interactive and piped paths; out-of-range is returned as an error,
  not an exit code, 8476d6f, `internal/cli/cmds.go` `ssh`), `sha256sum` output
  (`internal/vm/vm.go` `UploadVerifiedCtx`), `notLocal` commit lines
  (`internal/cli/cmds.go` `drain`), the `pull` bundle itself.
  Captured `OutputCtx` output shares a 32 MiB budget (`boundedRunBytes`).
- Repo-controlled content cloned on the machine: branch code, and
  `build.zig.zon` version string (`internal/remote/setup.sh`).
- Zig download index (`url` + `shasum` from one document, both
  validated before use since 87dd23a: URL pinned to
  `https://ziglang.org/*`, shasum 64 lowercase hex; both curl
  fetches there — index and tarball — now pin
  `--proto '=https' --tlsv1.2` (`5d58867`), so a redirect cannot
  downgrade the scheme or leave ziglang.org before those checks
  run; the tailcat download spliced into `cloudPrompt` carries the
  same pin — `internal/remote/setup.sh` Zig block;
  `internal/backend/cloud.go`).

### 2.3 Surface that no longer exists / never existed

Removed in 0.13.0: the implicit launch on any unknown argument (now `up`), the `--rvm-` flag prefix with its typo-distance and dashed-command guards (`nearRvmFlag`, `editDistance`, `dashedCommand`; no catch-all left to guard), the `upgrade` alias, and `--rvm-no-gauntlet` (now `--profile=shell`).

No HTTP/RPC server, webhook, message consumer, cron job, IPC beyond the SSH
agent socket and local tool CLIs, or admin/debug endpoint exists in the
shipped binary. The only listener in the tree is the test SSH server above.

## 3. Trust boundaries and data flow

1. **Operator → CLI.** Argv, env vars, and local files (keys, config,
   session state) are the operator's own. There is no second local user in
   the model; same-user processes are inside the boundary (T9, T12).
2. **CLI → GitHub (HTTPS).** Authenticated with `GH_TOKEN`/`GITHUB_TOKEN`
   or the `gh` keyring token (`internal/github/github.go` `TokenCtx`); the
   token is used only locally and is never uploaded. Release binaries are
   integrity-checked against a checksum file from the same release (T1).
3. **CLI → cloud agent (grok/agy prompt).** The prompt contains the user's
   SSH **public** key, the ntfy topic, a pinned tailcat version+SHA-256, and
   a wait interval — no secrets (`internal/backend/cloud.go`
   `cloudPrompt`; every spliced part is validated before formatting since
   `578cf5f`: `validPubkey` for the key line, `validPromptBase` for the
   ntfy base — https-only outside loopback tests, no userinfo/query/
   fragment/shell characters — and `validPromptTopic` for the topic
   segment). Since `7ab8fbd` the prompt's shell block also saves a
   fixed-region tailcat server key and serves under a restart loop, so
   the recorded address survives a server restart; and since `e47d8bb`
   step 2 ends the turn after `orphanAfter` (20 min) if the client never
   touched `~/.sortie-connected`. The prompt is an instruction to an LLM
   agent, not an
   enforced contract: the agent executes it on the VM, and deviation is
   undetectable except through §2.2 inputs. Topic and public key also appear
   in local argv (`grok cloud send -m`, tmux argv in
   `internal/backend/agy.go`), visible to other local processes while
   running. Two additions since the sync ride this boundary: (a) the sole
   launch's boot terminal (§2.1b) puts the same `tailcatBlock` now
   `flock`-serialized into the repo's personal Grok environment, to be
   run by the provider's shell at boot, outside any agent turn; its
   restore-after-address is best-effort (§5-B3/B4, §7 a crashed restore
   leaves a boot terminal that starts tailcat on later VMs of this repo);
   (b) the prompt's step 2 now tells the agent to install the repo's build
   dependencies system-wide or via `~/.profile` and write a summary to
   `ReadyFile` (`a714ec6`, `cloudPrompt`), and an operator `--rvm-message`
   (`ValidateMessage`: valid UTF-8, at most `MaxMessage`, no controls but
   newline/tab; prose for the agent, never spliced into a shell block,
   `internal/backend/cloud.go`) is appended verbatim prompt-injection
   surface the operator aims at their own agent, bounded by the same
   unenforced-prompt caveat. `Resume` (§2.1b) is a fourth, later message
   on this boundary: a fixed follow-up asking a finished agent to re-run
   step 3. The prompt's tailcat step is rerun-safe (`d523775`): a
   shared `/tmp/sortie-tailcat-<topic>.current` link reaches the per-run
   dir, a live server is reused, and stale-dir removal is
   shape-guarded (`/tmp/sortie-tailcat-??????`) — but the link name in
   shared `/tmp` still discloses the staging dir to topic guessers
   (T2). Since `7ab8fbd` the server also keeps a saved fixed-region
   key (`tc.private.json`, `tailcat genkey --fixed-region`) under a
   `setsid` restart loop (`while :; do ./tailcat serve --key=…`), so a
   server restart answers on the recorded address; a rerun first stops
   the dead supervisor's process group so an orphaned tailcat cannot
   hold the key (`internal/backend/cloud.go` `cloudPrompt`). The saved
   key file sits in the per-run `/tmp` dir beside the binary —
   same-user exposure as any staged file on the VM (T3 class), but a
   stable address means a restarted fake can re-claim the same recorded
   address without a new ntfy post (T2 residual unchanged: address
   secrecy still carries authenticity). Since `72988aa` a grok launch may
  instead (or also) place the same block, base64-encoded, as a boot
  terminal in the repo's personal Grok environment
  (`internal/backend/grokenv.go` `bootTailcat`, `withBootTerminal`,
  `deployGrokEnv`): the block then runs at VM boot before the agent
  acts, is read back to confirm, and is removed on restore — a failed
  write/restore only degrades to the agent step (`internal/backend/grok.go`
  `Provision`, `internal/cli/run.go` `soleLaunch`). `flock` in
  `tailcatBlock` serializes boot-terminal vs agent-step reruns so the
  two paths cannot start two servers.
4. **Cloud agent → CLI via ntfy.sh.** The tailcat address crosses a public
   third-party service with no message authentication; the 128-bit random
   topic (`internal/ntfy/ntfy.go` `NewTopic`) is the only protection, and
   ntfy.sh itself sees topic and address. See T2. Entropy failure is
   fail-closed: `NewTopicFrom` errors on a short read (never a zero-padded
   topic) and `NewTopic` returns that error (no panic path); provisioning
   aborts on it rather than launching on a guessable topic;
   a seeded `TopicReader` error aborts provisioning (`internal/backend/cloud.go`
   `provisionCloud`; since `d6c89f7` it persists the topic in the 0600
   session file before launch (`Session.Topic`, via `Env.Persist` =
   `Store.Save`) and reuses it on a mid-provision rerun instead of
   minting a second agent/topic, then clears it once `Addr` is
   recorded; a persisted topic must match `NewTopicFrom`'s shape
   (`sortie-` + 32 lowercase hex, `validTopic` in
   `internal/session/session.go`) or `Load`/`validate` rejects it.
5. **CLI → your SSH server.** Server host key verified against
   `~/.ssh/known_hosts`, recorded types pinned per host
   (`internal/vm/vm.go` `knownHosts`); client authenticated by key file
   plus every ssh-agent key (`auth`, reached only via `authFor`'s
   explicit `TransportSSH` case since 56e93f3 — an unknown transport
   is an error, never a fall-through to agent keys). The server then
   runs everything as your SSH user. Directory/permission hygiene on the
   server is the server's; the client writes under `~/.sortie/<id>/` plus the
   documented exceptions (§7).
6. **CLI → cloud VM via tailcat.** The WireGuard node key embedded in the
   tailcat address authenticates the server instead of the SSH host key,
   which is explicitly not checked (`internal/vm/vm.go` `dialTailcat`).
   Sound only if the address arrived authentically — see T2. The VM's SSH
   server accepts only the public key placed in the prompt, and the client
   offers only that key file's signer here (`authFor`/`fileKeySigner`) —
   no ssh-agent keys cross this boundary.
7. **CLI → machine filesystem.** Uploads land with `umask 077` and explicit
   modes: `vars`, `microagent.toml`, `deploy_key`, `known_hosts` 0600;
   scripts 0700; binaries 0755 (`internal/vm/vm.go` `UploadCtx`;
   `internal/cli/run.go` `install`). Binaries are re-hashed on the machine
   after upload (`UploadVerifiedCtx`). Secrets then live for the session's
   lifetime (T3, T4).
8. **Machine → GitHub.** The checkout uses the per-session deploy key via
   `core.sshCommand` under host alias `sortie-github`, with github.com's
   ed25519 host key pinned in the uploaded `known_hosts`
   (`internal/remote/setup.sh`; `internal/github/github.go` `HostKey`).
   `run.sh` re-exports that command as `GIT_SSH_COMMAND` under
   `umask 077` so gauntlet's own pushes use the deploy key without
   depending on repo config (`82cfd99`, `internal/remote/run.sh`);
   `setup.sh` turns repo-local `commit.gpgsign`/`tag.gpgsign` off on
   cloud VMs so the provider's global signing key does not attribute
   the operator's commits (`03eb3ba`, `internal/remote/setup.sh`).
   Without a deploy key, cloning falls back to HTTPS and, on Grok, to the
   VM's own short-lived token (`internal/cli/run.go` `start` warning).
9. **Machine workload.** gauntlet/microagent run as the SSH user with the
   deploy key and microagent config on the same filesystem (T3). The only
   sandbox input sortie contributes is `--sandbox-write ~/.cache`
   for review runs, overridable by the operator's own `--no-sandbox`
   (`internal/remote/run.sh`). `run.sh` is one-shot (see note after
   boundary 11).
10. **Machine → local repo.** `pull` fetches a bundle over SSH into the
    local `.git` dir (capped at 2 GiB, `maxBundleBytes` in
    `internal/cli/cmds.go` `pull`) and fetches refs under `refs/remotes/sortie-<id>/*`
    (`internal/cli/cmds.go` `pull`), then fsyncs the fetched files and
    their directories before acking (`syncFetchedRefs`, `1017e1f`;
    already-synced paths skipped on the re-walk since `cb8c2c3`,
    `synced` — a renamed-in pack is a new path and is never skipped). `rm` saves `run.log` locally
    (0600, in a 0700 dir, via a fsynced temp renamed over `ID.log` so a
    failed transfer never truncates a prior copy, `saveRunLog`/`errLogUnchanged`)
    and refuses to wipe work not present locally unless `--force` (`drain`, `notLocal`). A rerun `rm` whose machine
    session dir is already gone converges without truncating the saved
    log (`sessionGone` in `drain`). Since 11b973f cloud is covered the same way: an unreachable cloud session under `rm --force` writes the `unreachable:` `.dropped` record before releasing (Release archives the agent but destroys the unchecked remote-only checkout), and a failed work check on either kind writes `unchecked:` — the evidence write fails closed even under `--force` (`removeOne`, `drain`, `writeDroppedWork`).
11. **Build → binary.** `update` downloads the latest self-release,
    verifies it the same-origin way (T1), and atomically replaces the
    executable (`internal/cli/update.go` `update`, `replaceFile`;
    the replaced binary is kept beside it as `<binary>.prev`, one
    generation, fail-closed hard link before the rename — a link or
    dir-sync failure aborts with the old binary intact (`bcd3297`,
    `replaceFile`) — so a bad release rolls back locally by renaming
    it back, subject to the session-JSON compatibility trap in
    `docs/recovery.md`).

On the machine, `run.sh` claims a one-shot `running` marker
(`set -o noclobber`) and `setup.sh` refuses to relaunch over a live tmux
session or an `exit-code`, so a replay cannot run gauntlet twice
(duplicate commits/pushes) — a stale marker from a killed run blocks
only a manual relaunch (`internal/remote/run.sh`, `setup.sh`).

### Secrets flow (where credentials enter, live, leave)

| Secret | Enters | Lives | Leaves |
|---|---|---|---|
| SSH private key / agent keys | Local disk / agent, never copied | Local only; signers offered per connection — agent + file on the ssh backend, file-only on tailcat (`internal/vm/vm.go` `auth`, `authFor` (explicit per-transport cases, unknown transport refused, 56e93f3), `fileKeySigner`) | Never transmitted; only its public half enters the cloud prompt |
| GitHub token | Env or `gh` keyring (`internal/github/github.go` `TokenCtx`) | Local process memory only | Never sent to the machine; used for API calls and deploy-key management |
| Grok session token | `~/.grok/auth.json` (`internal/backend/grok.go` `grokToken`; decode capped at 1 MiB per call, `de8f94d`; symlinked final component refused via `OpenNoFollowRegular`, 2b03014) | Local process memory; `Authorization` header to `api2.cursor.sh` (`rpcClient` holds redirects to the initial host, `aa83770`) | Never sent to the VM by this code |
| microagent config | Local file (`MICROAGENT_CONFIG` or `~/.microagent/config.toml`) | Uploaded 0600 to `~/.sortie/<id>/microagent.toml` for the session; deleted only by wipe | Removed by `rm` drain/wipe or launch rollback (non-cloud); cloud: persists until VM recycling |
| Per-session deploy private key | Generated locally (`internal/cli/run.go` `newDeployKey`) | Uploaded 0600 to `~/.sortie/<id>/deploy_key`; corresponding public key registered on GitHub with ID in session JSON | File wiped with the session dir; GitHub key deleted on `rm`/successful rollback (delete retries transient failures, d523775). Failed cleanup keeps both until retry |
| ntfy topic | Generated per cloud launch (`internal/ntfy/ntfy.go` `NewTopic`/`NewTopicFrom`) | In the agent prompt, the sole launch's Grok boot terminal (`grokenv.go`, until restored), and in ntfy.sh polls | Persisted in the 0600 session file before launch so a crash during the address wait resumes on the same topic (no second agent); cleared once the address is recorded, no rotation or second use |
| tailcat address | ntfy message | Stored in session JSON (`Addr`) | Session file deleted on `rm` |

Rotation: the deploy key is fresh per session (the only rotation). The SSH
key, GitHub token, grok token, and microagent config are operator-managed
with no expiry handling in this code. Session IDs are timestamps
(`internal/session/session.go` `NewID`, UTC `YYYYMMDD-HHMMSS`; legacy
`MMDD-HHMMSS` still loads via the one `ValidID`/`validID` gate) — locators,
not secrets. Persisted `Created` is normalised to UTC on save/load/claim
(`normalizeCreated`); `ls` age treats a zero `Created` as unknown (0), not
year 1 (`internal/cli/cmds.go` `sessionAgeAt`).

## 4. Assets and impact

| Asset | Where (evidence) | Impact if compromised |
|---|---|---|
| SSH private key + agent keys | `internal/vm/vm.go` `KeyPath`, `auth` | Access to every server authorizing that key, including the user's own ssh-backend servers |
| GitHub token (env or `gh` keyring) | `internal/github/github.go` `TokenCtx` | API control as the user, including creating deploy keys on repos they administer |
| Grok/Cursor session token | `~/.grok/auth.json`, `internal/backend/grok.go` `grokToken` | Cloud-agent control under the user's provider account (quota in T11/A4) |
| microagent config contents | `internal/cli/run.go` `install` | Whatever credentials the operator's config holds become usable from the machine for the session's lifetime (T3/T4) |
| Per-session deploy private key + its GitHub registration | `internal/cli/run.go` `newDeployKey`, `install`; `internal/session/session.go` `DeployKeyID` | Push access to exactly one repo until deleted (T5) |
| sortie binary + release cache | `internal/cli/update.go`; `internal/github/github.go` `FetchLatest` | Persistent local code execution on next invocation (T1) |
| Local repo and unpushed/unpulled work | `internal/gitrepo/gitrepo.go` `Check`; `internal/cli/cmds.go` `drain` | Loss or tampering of the operator's code; `rm` guards the remote-only copy |
| Remote compute/quota | Grok/agy provider limits (`internal/backend/grok.go`, `agy.go`) | Exhaustion blocks launches; a held-open agent keeps billing/holding a slot |
| Session state (addr, user, workdir, args) | `internal/session/session.go` | Misdirection of later commands, including destructive `rm --force` and `wipeCmd` targeting (T9) |
| Grok per-repo boot environment (session topic + pubkey block, provider-side) | `internal/backend/grokenv.go` `bootTailcat`; restored after address/failure, left armed on a crashed restore | A later VM of the same repo starts tailcat for a stale topic at boot, outside any agent turn (T2 class; no secret value, but persistent until a launch cleans it) |
| gauntlet/microagent/Zig binaries on the machine | `internal/cli/run.go` `install`; `internal/remote/setup.sh` | Trojan workload running with the secrets in T3 |

## 5. Threats per boundary (STRIDE, tied to entry points)

Packet-level and dependency-CVE classes are out of scope here (deps-review).
Classes below use the boundary numbers from §3.

- **B2 GitHub (priorities T1).** Tampering: same-origin checksum gives
  consistency, not authenticity — a hostile release passes its own
  checksum. Elevation of privilege: `update` turns a bad release into a
  replaced local executable. Spoofing of `api.github.com` itself is left to
  TLS.
- **B3→B4 cloud launch (T2, T6).** Spoofing: anyone with the topic posts a
  plausible `tailcat=tc…` as the lone report in a poll (two different
  addresses in one poll are refused, `poll`). Tampering: wrong address denies the real
  VM or substitutes an attacker endpoint. Information disclosure: topic +
  address are visible to the provider's agent and to ntfy.sh. The prompt
  itself is an unenforced instruction to an LLM (A3). The prompt's
  tailcat step is rerun-safe (`d523775`): a shared link
  `/tmp/sortie-tailcat-<topic>.current` (topic-shaped name) points at the
  per-run `mktemp -d /tmp/sortie-tailcat-XXXXXX` dir (`cloudPrompt`,
  `05f69a2`); on rerun a live pid+address is reused (a `posted` marker
  in the dir suppresses a duplicate address post; a marker is written
  only after a successful post, so an undelivered address is retried),
  else the
  stale dir is removed only if it matches `/tmp/sortie-tailcat-??????`
  (shape-guarded `rm -rf` in shared `/tmp`) — the server rebinds on a
  fresh dir instead of truncating `tc.log` under a live server and
  posting an empty address. Download is skipped when `./tailcat`
  already exists; the checksum probes `sha256sum` then `shasum -a 256`
  (`dbecc2d`). It still fails loudly and gates step 2 (87dd23a): a
  post-wait `grep -q 'address:'` plus a final non-empty-address
  `test -n`, and step 2 runs only if step 1 exited 0 — a dead server
  no longer leaves the agent's turn open posting nothing
  (`internal/backend/cloud.go` `cloudPrompt`).
  Since `eaa886e` the same block also runs unattended at VM boot from
  the repo's personal Grok environment ("+S+"2.1b): tampering there is
  provider-side persistent state the client rewrites (restore is
  best-effort, no retry beyond the 1-minute `WithoutCancel` window), so
  a crashed restore leaves the boot terminal armed for every later VM
  of that repo and re-posting a stale session's topic/address shape
  (T2 class, now without any agent turn to observe). The boot write
  itself is gated to sole launches (`soleLaunch`, 15-min window) so two
  concurrent launches cannot overwrite each other's boot block; a
  launch that is not sole silently falls back to the agent-run block.
  `Resume` (`72988aa`) adds a repudiation/availability nuance here:
  a finished agent is re-opened by a fixed follow-up whenever local
  probes still see the run as `running` (status/wait once, attach
  every 2 min) — bounded to `Finished` only, never `Unknown`, one
  attempt per probe, so a provider flicker cannot spam follow-ups, but
  a genuinely finished VM is deliberately held again, extending the
  T3/T4 secret-lifetime window on that VM until the run ends.
  `tailcatBlock` is now `flock`-serialized so the boot terminal and
  step 1 cannot race one staging dir (`internal/backend/cloud.go`,
  `eaa886e`); the restarted-server wait now polls the log for its
  address line instead of trusting the pid alone (`4b343f3`).
- **B5 your SSH server.** Spoofing is mitigated by `known_hosts` pinning
  (`internal/vm/vm.go` `knownHosts`, permanent error on mismatch); the
  residual is a server you mis-recorded once with `ssh`, which this code
  trusts thereafter. Tampering/EoP after connect is total by design: the
  server runs your commands as your user (see abuse case A2).
- **B6 tailcat.** Spoofing resistance rests entirely on address secrecy
  (B4) because the SSH host key is unchecked. Info disclosure: the server
  learns your file-key public key by being dialed (`authFor`/
  `fileKeySigner` — agent keys are not offered here), and sees a session
  from your key pair.
- **B7/B9 machine filesystem and workload (T3, T4, T10).** Information
  disclosure: secrets readable by any same-user process; no per-workload
  isolation. Tampering: shared Zig cache and session dir are writable by
  the workload itself across runs. DoS: workload can fill the machine,
  hold the tmux session, or prevent release-file creation.
- **B8 GitHub push path (T5).** EoP: write deploy key usable by anything on
  the machine that can read it, for one repo, until deleted. Repudiation:
  pushes via deploy key are attributable to the key title
  (`sortie <id>`, `internal/github/github.go` `AddDeployKey`), not to
  a person.
- **B10 return path (T7).** Tampering: crafted bundle/objects from a
  hostile machine reach local git. Info disclosure: the saved
  `run.log` is the one deliberate local copy of remote output
  (0600, `internal/cli/cmds.go` `drain`).
- **Local state (T9, T12).** Tampering: session JSON fields drive dial
  targets and remote paths; shape is validated on load and on save
  (`Load` rejects unknown keys, trailing data, id mismatch, unknown
  backend/transport; `validate` fuller field-shape checks are called by
  `Load` and `save`/`Save`/`SaveNew` — there is no `Claim` store method;
  exclusive ID reservation is `SaveNew`'s atomic `Link`, `9539e50`);
  since 56e93f3
  `validate` also enforces backend↔transport pairing
  (`validTransportForBackend`: `ssh` backend only with `TransportSSH`,
  cloud backends only with `TransportTailcat`, empty transport only
  with empty addr) so a contradictory file cannot dial/authenticate as
  a different machine kind than its backend lifecycle assumes; since
  `eabde34` `validate` also pins a present `Workdir` to the exact
  provisioned shape for its backend (`grok` `/workspace`;
  `agy`/`ssh` `~/.sortie/<id>/<repo-name>` from the file's own ID/repo),
  so a crafted file naming `/`, `~`, a sibling session's checkout, or
  another backend's shape cannot load and reach the remote
  `rm -rf "$WORKDIR"` in `setup.sh` (which re-checks as a coarser
  prefix guard: `/workspace` or `$HOME/.sortie/$ID/*` only), and
  `authFor` fails closed on an unknown transport rather than falling
  through to agent keys (`internal/vm/vm.go` `authFor`,
  `internal/vm/transport_auth_test.go`); `Load` also rejects a
  non-UTF-8 file outright and `textbound.HasControl` rejects C1, bidi, zero-width
  and format characters in fields later interpolated into remote shell
  commands (`internal/textbound/textbound.go` `HasControl`, `internal/session/session.go` `Load`)
  but there is no integrity/authenticity check against a same-user
  writer (since `930d643` a *second* local user is refused at the
  `openSessionFile` chokepoint — unix: regular, ≤0600, uid-matched,
  no-follow; Windows: symlink/non-regular only — `internal/session/fileguard_unix.go`,
  `fileguard_windows.go`, `load_guard_test.go`), and the state dir is chmodded 0700 on every save. A demonstrated instance: an ID-less `rm` once
  removed another repo's session in end-to-end testing; fixed by scoping
  resolution to the current repo (`internal/session/session.go`
  `Resolve`; CHANGELOG 0.1.1). Since 11b973f one corrupt file no longer
  aborts `ls` (`List` skips it, names it in a joined error, and `ls`
  warns and lists survivors — there is no `ListCorrupt` type/helper) —
  availability isolation, not
  acting on the bad file; exact-ID commands still refuse it. That
  class — acting on the wrong session —
  is the one this codebase's history shows recurring, so resolution
  scoping deserves regression attention in future passes.
- **Availability.** Bounded pieces: HTTP timeouts everywhere, retry policy
  of 5 attempts (`internal/retry/retry.go`; GitHub API calls retry only
  for safe methods — GET/HEAD plus the idempotent
  `DELETE /repos/*/keys/*` deploy-key delete, whose rerun is a
  404-as-success, `d523775` `retrySafeDelete` in `internal/github/github.go`
  `api` — so the mutating `POST /keys` create still gets one attempt and
  a lost response cannot duplicate a deploy key; injected clock/sleep
  seams keep those waits testable without real backoff, `bbc50d9`
  `nowTime`/`retryPolicy`). Session `Created` is persisted as a plain
  UTC wall instant (`normalizeCreated`, `internal/session/session.go`)
  with no monotonic enrollment (there is no `monotonicNow`); display age
  clamps a backward clock step at zero (`sessionAgeAt`,
  `internal/cli/cmds.go`), and in-process waits use monotonic timers
  (context deadlines, `time.After`). The trust-lock stale break
  re-stats `(dev,ino)` before `Remove`
  so a successor's fresh lock is never deleted (`9331e83`,
  `internal/backend/trustlock.go` `acquireTrustLock`);
  `internal/github/github.go` `api`; Grok RPC likewise: only
  `GetBackgroundComposerInfo` retries, `ArchiveBackgroundComposer` gets
  1 attempt — `internal/backend/grok.go` `rpcReadOnly`/`rpcAttempts`),
  512 MiB streamed binary cap + 16 MiB checksum cap, 32 MiB shared budget
  on captured remote output (2-minute self-bound in `OutputCtx`/`UploadCtx`;
  cancelling a `RunCtx` closes the SSH connection —
  `internal/vm/vm.go` `runCtx`; since `28a0895` every `execctx` child and
  the `tmux` pipe waits carry `WaitDelay=5s`, so a descendant outside the
  process group holding the pipes cannot hang `Run` past the ctx),
  `wait` gives up after 5 missed polls; the ntfy address wait is bounded
  by the command ctx/overall timeout the same way (`a192ac4`, caller
  cancel stays `errors.Is`-visible)
  (`internal/cli/cmds.go`), subprocess captures bounded via
  `textbound.NewBoundedWriter` and HTTP error bodies drained for reuse via
  `textbound.ReadSnippet` (3888a82, T11); `rm` log salvage capped at
  256 MiB (`maxLogBytes` in `saveRunLog`, 72654ed), `rev-list` capped
  at one commit (`--max-count=1` in `CheckCtx`), and the `rm` work-check
  listing capped at 4096 lines (`maxDrainCheckLines`, `bd1be6b` — over
  the cap is a failed check recorded `unchecked:`, not a truncated
  complete-looking list; since `66fc06d` the remote command itself is
  `git log -n <cap+1>`, so one extra line proves overflow without
  streaming an unbounded history over SSH). Residual unbounded
  pieces are T11 (`attach`/`logs` streaming, plain `VM.Run` via
  `streamCmd`); local subprocess cancellation now kills the process
  group on Unix (`internal/execctx`, 05f69a2), except the daemonizing
  agy `tmux` launch which stays child-scoped under `tmuxTimeout`.
  There is no quota on sessions
  or concurrent launches in the client (A4).

## 6. Mitigations mapping

| Control | Covers | Evidence |
|---|---|---|
| ssh-backend host key verified against `~/.ssh/known_hosts`; recorded key types only offered; mismatch/unknown is permanent, never retried | Spoofing on B5 | `internal/vm/vm.go` `knownHosts`, `handshake`; `internal/vm/vm_test.go` `TestUnknownHostKeyFailsFast` |
| ML-KEM-768/X25519 preferred key exchange on both SSH dial paths, classical fallback retained (harvest-now/decrypt-later resistance for the shell carrying session secrets) | Record-now-decrypt-later on B5/B6 key exchange | `internal/vm/vm.go` `sshKeyExchanges`, `dialSSH`, `dialTailcat` (both set `ssh.Config.KeyExchanges`); `internal/vm/kex_test.go` |
| tailcat server authorized for exactly one public key, published only inside the agent prompt; client offers only that key-file signer on tailcat (`authFor`/`fileKeySigner` — no ssh-agent keys offered to a cloud VM arrived at over unauthenticated ntfy), while the ssh backend offers file + all agent keys (`auth`). Since 56e93f3 the split is explicit and fail-closed: `authFor` switches on transport (`TransportTailcat`/empty → file signer, `TransportSSH` → `auth`, anything else → error), and session `validate` rejects backend/transport pairs the backend never provisions (`validTransportForBackend`) | Unauthorized SSH to cloud VM; unrelated-key disclosure to a disposable/fake VM; wrong-kind dial/auth from a mismatched session file (residual T8) | `internal/backend/cloud.go` `cloudPrompt`, `validPubkey`; `internal/cli/run.go` `prepare` (derives the public half via `vm.FileKeyPubAndErr`, never reads the sibling `.pub`); `internal/vm/vm.go` `authFor`, `fileKeySigner`, `auth`; `internal/session/session.go` `validTransportForBackend`; `internal/vm/transport_auth_test.go`, `internal/session/transport_backend_test.go` |
| tailcat download pinned by version and SHA-256, checked on the VM before execution; server key saved with `genkey --fixed-region` and served under a `while :` restart loop (`sleep 3`), so a crashed tailcat server returns on the same recorded WireGuard address instead of an ephemeral new one (`7ab8fbd`); prompt pieces spliced into the shell block validated before fmt (`validPromptBase` https-only/no-userinfo/no-query/shell-char-free with loopback-http test carve-out, `validPromptTopic` `sortie-`+token shape, `578cf5f`) plus `validPubkey` gating the key line; step 2 in the same prompt re-checks `test -e ReleaseFile` and, if the client never touched `~/.sortie-connected` (`ConnectedFile`, touched by `run.go` on first cloud connect) within `orphanAfter` (20 min), echoes `RELEASE` so an abandoned launch ends its turn instead of holding a quota slot (`e47d8bb`) | Tampering of the tunnel binary on B6; shell injection via a future/env-driven ntfy base or topic; VM/quota-slot exhaustion after an abandoned launch (A4 residual: a connected session still holds its slot until `rm`) | `internal/backend/cloud.go` `tailcatVersion`, `tailcatSHA256`, `cloudPrompt`, `validPromptBase`, `validPromptTopic`, `validPubkey`, `ConnectedFile`, `orphanAfter`, `ReleaseFile`; `internal/cli/run.go` connect path (`touch ConnectedFile`); `internal/backend/cloud_prompt_idem_test.go` |
| WireGuard node key in the tailcat address authenticates the server in place of the SSH host key | Spoofing on B6 (conditional on address authenticity, T2) | `internal/vm/vm.go` `dialTailcat` |
| Secrets only over SSH: deploy key and microagent config uploaded with `umask 077` at 0600 and remote-synced before the rename ack (`sync` on both sides, `6985702`); never in prompt, argv, or log lines; GitHub/grok tokens never uploaded. (The prompt does carry the ntfy topic, the SSH public key, and the tailcat address shape; the boot-terminal copy of `tailcatBlock` carries the same three and no secret, base64-wrapped for Grok's shell round-trip, `internal/backend/grokenv.go` `bootTailcat`.) | Info disclosure on B3, B7 | `internal/cli/run.go` `install`; `internal/vm/vm.go` `UploadCtx`, `uploadCmd`; `internal/backend/cloud.go` `cloudPrompt` params |
| Grok boot terminal written only for a sole launch (no other addressless same-repo session in `backend.BootWindow()` = `AddressTimeout` + 5 min, `soleLaunch`; a zero `Created` counts as crashed, `fdf7554`); prior environment restored after the address or on failure (also clearing a crashed launch's leftover); write verified by read-back comparing JSON values (`sameJSON`, `18a2b9f` — the server may reformat its stored copy, so a byte compare would report a taken write as lost; an already-equal resend is skipped, `f3d880d`; every write carries a fresh whitespace nonce, `grokEnvMark` (counter + `crypto/rand`, `4560b96`) — the old `UnixNano` wall-clock mark repeats after a backward clock step or a replayed fixed `App.Now`, and a text-equal write is dropped by Grok, so the boot terminal never deploys) (`deployGrokEnv`); prompt pieces validated before splicing (`validPromptBase`/`validPromptTopic`/`validPubkey` in `tailcatBlock`) and the block `flock`-serialized against the agent's step 1 | Stale/overwritten boot block starting tailcat for the wrong session on B3/B4; shell injection via the boot shell | `internal/backend/grokenv.go` `bootTailcat`, `withBootTerminal`, `deployGrokEnv`; `internal/cli/run.go` `soleLaunch`; `internal/backend/cloud.go` `tailcatBlock` |
| `Resume` reopens only a proven-`Finished` agent (never `Unknown`), with a fixed follow-up string, one attempt per probe (`rpcAttempts` non-read-only = 1), under `probeTimeout`; callers gate on the remote run still reporting `running` (`status`/`wait`), an active `attach` or interactive `ssh` (`resumeWhile`, `9f4bd20`), or — once, during provisioning — a `Finished` agent that ended its turn before posting its address (`provisionCloud` `alive`, `fdf7554`); `Status` maps `_QUEUED`→`Running` / `_PAUSED`→`Stopped` so `Release` neither strands a queued agent nor asks to resume a paused one | Manufactured follow-ups during a provider outage; retaining a finished VM past its run (residual: deliberate hold extends T3/T4 lifetime while the run is live) | `internal/backend/grok.go` `Resume`, `holdFollowup`, `Status`; `internal/cli/cmds.go` `resumeAgent`, `canResume`, `resumeEvery`, `resumeWhile`, `ssh`; `internal/backend/cloud.go` `provisionCloud` |
| Installed-version probe result is shape-gated before it can enter session state: exactly two `name version` lines (`releaseTag`), then `validVersion` on the saved pair; any other output keeps the recorded versions | A hostile/silent machine overwriting `ls` record with arbitrary strings (display/shell sinks downstream re-validate on save) | `internal/cli/cmds.go` `refreshVersions`, `releaseTag`; `internal/session/session.go` `validVersion` |
| Pre-launch refusals: launching needs `up`; any `up` flag sortie does not define, or a bare argument before `--`, is a usage error before provisioning, and the message never echoes the flag name; profile, profile file, env file, and image are read and validated before a machine starts | Operator-error launches spending a VM/agent slot and minutes of installs only to be refused later (availability, not a trust boundary); a stray secret in a mistyped flag reaching the terminal | `internal/cli/cli.go` `dispatch`, `parseRunFlags`; `internal/cli/profile.go` `readProfile`, `checkEnvFile`; `internal/cli/help_test.go` `TestLaunchNeedsUpAndDashDash` |
| Stale-temp sweeps unlink only plain regular files directly inside the creator's dir past the age bound (`Lstat` mode check, never symlinks/dirs), best-effort, beside temp creation so a sweep cannot take the caller's live file; clock injected (`PruneStaleTempsAt`) for replay determinism | Kill-stranded temp accumulation (disk-fill DoS: 2 GiB bundles, 256 MiB logs, whole release binaries) in shared dirs; symlink/dir deletion via a crafted entry | `internal/textbound/prune.go` `PruneStaleTemps`, `PruneStaleTempsAt`; callers in `internal/github/github.go`, `internal/session/session.go`, `internal/cli/cmds.go`, `internal/cli/cmds.go` `saveRunLog` |
| Release-cache tree created 0700 (`fetchRelease` `MkdirAll` 0o700 like the session store, `53ceb41`); newly downloaded binary stays 0600-until-verified then 0755 as before | Another local user listing/reading the executed binary cache tree (residual: pre-existing 0755 trees not tightened) | `internal/github/github.go` `fetchRelease` |
| Release downloads SHA-256-verified against the release checksum file; asset URLs allowlisted to https on GitHub hosts (`urlAllowed`/`safeParsedDownloadURL` for both the checksum file and the binary via `download`/`downloadTo`, `trustedDownloadURL` loopback-test carve-out only, `50c6b91`; no `Authorization` header on binary download); every `/repos/` path built from `repoEscaped` (`578cf5f`); cache re-verified on reuse and pruned to the two newest versions per repo (`pruneReleaseCache`); uploads re-hashed on the machine | Corruption in transit/storage, redirect to internal/non-GitHub hosts, endpoint escape via a crafted repo string, and unbounded cache accumulation (consistency, not authenticity — T1) | `internal/github/github.go` `FetchLatest`, `checksumFor`, `download`, `downloadTo`, `urlAllowed`, `safeParsedDownloadURL`, `trustedDownloadURL`, `repoEscaped`, `pruneReleaseCache`; `internal/vm/vm.go` `UploadVerifiedCtx` |
| github.com ed25519 host key pinned for the deploy-key alias; `IdentitiesOnly=yes` | MITM on B8 from a hostile VM network | `internal/github/github.go` `HostKey`; `internal/remote/setup.sh` |
| Fresh per-session deploy key, scoped to one repo; add is idempotent (list-then-POST, reconcile on 422/lost response, plus a `FindDeployKey` title+pubkey adopt in `start` when the create reply is lost, so no unrecorded write key leaks); GitHub API calls retry only for safe methods (GET/HEAD plus idempotent `DELETE /repos/*/keys/*`, `retrySafeDelete`, `d523775`), so the mutating `POST /keys` create still gets one attempt, and Grok's mutating `ArchiveBackgroundComposer` likewise gets one attempt while read-only `GetBackgroundComposerInfo` retries, and `Release` reconciles by status first so a lost-response archive retry does not issue a second mutation (40ab044; proven-live only since `0561cd3` — `Unknown` fails closed, session kept); deleted on `rm`/rollback success (a 404 matched by numeric `statusError.Code`, not body text; a lost delete response retries and a rerun 404 counts as success, `d523775`); `rm`/rollback also sweep by unique title (`DeleteDeployKeysByTitle`, `f83e7b4`) for a key whose ID never reached the session file; `ls` marks sessions still holding one | Blast radius of B8 (lifetime risk remains, T5) | `internal/github/github.go` `AddDeployKey`, `FindDeployKey`, `listDeployKeys` (bounded at `deployKeyMaxPages` 100 pages / 10k keys with a per-page `match` early exit and a one-page peek so exactly-max is not a false overflow, `cb8c2c3`), `api`, `retrySafeDelete`, `statusError`, `DeleteDeployKey`, `DeleteDeployKeysByTitle` (no `findDeployKey` helper exists — `FindDeployKey` is the one list-and-match entry); `internal/backend/grok.go` `rpcReadOnly`, `rpcAttempts`, `Release`, `Status`; `internal/cli/run.go` `newDeployKey`, `start`, `rollback`; `internal/cli/cmds.go` `list`, `removeOne` |
| Remote `vars` values single-quoted; tmux targets quoted (zsh `=` expansion); bundle base commit quoted | Shell injection via repo/branch/arg values on B7 | `internal/remote/remote.go` `Quote`, `Path`; `internal/cli/cli.go` `tmuxTarget`; `internal/cli/cmds.go` `pull` |
| Session resolution never crosses repos without an explicit ID | Wrong-session destructive actions | `internal/session/session.go` `Resolve` |
| `rm` saves the log (0600, via fsynced temp renamed over `ID.log`, `saveRunLog` capped at 256 MiB (`maxLogBytes`, 72654ed) — a failed/empty transfer never truncates a prior copy, `errLogUnchanged`), refuses to wipe machine-only work unless `--force` (which first fsyncs a `ID.dropped` record, 0600, in the 0700 logs dir — shas when checked, `unreachable:`/`unchecked:` lines naming no shas when not, in `removeOne`/`drain` — a failed evidence write fails closed even under `--force`; the record is written to a unique temp and renamed over the target, so concurrent `--force rm` runs cannot interleave a torn file, 28dd8b9, `writeDroppedWork`); a rerun `rm` over an already-wiped machine dir succeeds without truncating the saved log (`sessionGone`); a cloud session whose agent launched but whose address never arrived (`Addr == ""`, `Agent != ""`) records the same unreachable dropped-work evidence under `rm --force` before `Release` archives it (27ccb2f, `removeOne`/`writeDroppedWorkAt`) — no agent means nothing was launched, so no record; failed launch rolls back (wipe non-cloud under `RunCtx`/`rollbackTimeout`, release, delete key, forget session) | Data loss on B10/B7 | `internal/cli/cmds.go` `drain`, `saveRunLog`, `errLogUnchanged`, `removeOne`, `sessionGone`, `notLocal`, `writeDroppedWork`; `internal/cli/run.go` `rollback`, `rollbackTimeout`; `internal/cli/logsalvage_test.go`, `drain_rerun_test.go` |
| Session `Workdir` pinned to provisioned shapes (`eabde34`): `validate` requires exactly `/workspace` (`grok`) or `~/.sortie/<id>/<repo-name>` from the file's own ID/repo (`agy`/`ssh`); empty stays loadable for legacy minimal files. Covers broad-path and sibling/cross-backend `rm -rf` targeting via a crafted session file (residual: internally-consistent wrong values, T9) | `internal/session/session.go` `validate`; `internal/backend/backend.go` `Workdir` (`Workdir()` in `grok.go`/`agy.go`/`ssh.go`); `internal/session/workdir_validate_test.go` |
| Session-file ownership chokepoint (`930d643`): `openSessionFile` refuses a symlink, non-regular, wider-than-0600 or foreign-uid file on unix (via the open handle, `O_NOFOLLOW`, 1 MiB cap `fcb62ca`) and a symlink/non-regular file on Windows (`internal/session/fileguard_unix.go`, `fileguard_windows.go`, `load_guard_test.go`); state dir chmodded 0700 on every save (tightens pre-existing wider dir); on a first save the newly created ancestor dirs are fsynced too (`missingDirs`/`save`, `ab145e0`), including the store dir itself in its parent (dropped from the walk until 27ccb2f — a power loss could roll an acked first session back to no-store at all while the launch had already provisioned a machine and deploy key); `save` also enforces the 1 MiB `maxSessionFileBytes` bound at both write seams (`Save`/`SaveNew`, 106d69a), so an oversized record fails at write instead of being acked and then rejected as corrupt at `Load`; session files via temp+rename (`Save`) or atomic install (`SaveNew` via `Link`, used by launch in `internal/cli/run.go` so a same-second concurrent launch gets `ErrExists` and retries under a fresh ID instead of overwriting — `9539e50`; there is no `Claim` method); saved logs 0600 in 0700 dir (chmodded on pre-existing dirs too, `drain`, and on the `removeOne` force-drop evidence path, `ab145e0`; both now via `ensureLogDir` in `internal/cli/cmds.go`, which also fsyncs each newly created ancestor — `textbound.SyncDir`, home in `internal/textbound/display.go` (on Windows via `golang.org/x/sys/windows.FlushFileBuffers`, `syncDirHandle`, `14628d8` — the new direct `x/sys` require) — so the first-ever `rm` salvage/evidence cannot roll back to no-`logs/` after the machine copy is wiped, `d42eb6d`); trust-file writes 0600 under a cross-process lock (`acquireTrustLock`, `internal/backend/trustlock.go`, in both `trustGrokFolderAt` — which also chmods `~/.grok` to 0700 — and `trustAgyWorkspace`, so concurrent launches cannot duplicate TOML sections or lose an agy entry; the stale break re-stats the observed file key (dev+ino+mtime+size — version included because unlink+create recycles inode numbers) before `Remove` (`9331e83`) so a successor's fresh lock is never deleted, and release removes only its own lock file key (`28dd8b9`); acquire deadline exceeds the stale threshold so a crashed holder lock is breakable on rerun (45s > 30s), and a stale-broken predecessor cannot dissolve a successor's live lock so a stale-broken predecessor cannot dissolve a successor's live lock); grok trust paths render via `tomlQuote` (valid TOML `\uXXXX` escapes, never Go `%q` `\xHH`/`\v`) with `tomlUnquote` decoding legacy files (`4d2281e`, `internal/backend/grok.go`); agy settings preserve unknown values verbatim (`json.RawMessage`, `4d2281e`) and surface dir-sync failures (`3eb9ad8`); the trusted-workspaces list is capped at 1024 entries (`maxTrustedWorkspaces`, 28e01fc — it grows by one per session dir and `Release` never shrinks it, so past the cap a new trust fails loudly instead of the settings file growing without bound across launches); `agy` `Status`/`Release` distinguish tmux-absent (exit 1, `tmuxAbsent`) from broken tmux (→ `Unknown`/error, never a false stopped/released) | Other-local-user disclosure/tampering, same-second launch races, and shared-state corruption by concurrent reruns (residual same-user crafting remains, T9) | `internal/session/session.go` `Save`, `save`, `SaveNew`; `internal/cli/run.go`; `internal/cli/cmds.go` `drain`; `internal/backend/grok.go` `trustGrokFolderAt`; `internal/backend/agy.go` `trustAgyWorkspace`, `tmuxAbsent`, `Status`, `Release`; `internal/backend/trustlock.go`; `internal/backend/trust_concurrent_test.go`, `agy_tmux_test.go` |
| Random 128-bit ntfy topic per launch (entropy read is fail-closed: short read errors, `NewTopic` returns that error — never a zero/predictable topic, no panic path); address regex; poll/address timeouts; poll redirects held to the initial host (`pollClient`, 2b03014); agent-liveness check during the wait; conflicting addresses in one poll refused promptly (`ErrConflict`, no waiting out the timeout); grok provision/launch reruns adopt the recorded agent instead of spawning a second `grok cloud send` (deb113e, §7); corrupt remote exit statuses refused for both `wait` (file) and `ssh` (`ExitStatus`, 8476d6f) | Address guessing on B4 (lone first-message spoofing remains, T2); poll redirect to an internal/metadata host; duplicate-agent quota leak on retry; exit-code truncation (`256`→`0`) | `internal/ntfy/ntfy.go` `NewTopic`, `NewTopicFrom`, `WaitAddress`, `poll`, `pollClient`, `ErrConflict`; `internal/ntfy/conflict_test.go`, `internal/ntfy/topic_test.go`, `internal/ntfy/redirect_test.go`; `internal/backend/cloud.go` `provisionCloud`; `internal/backend/grok.go` `launchAt`; `internal/cli/cmds.go` `wait`, `ssh` |
| Timeouts on all HTTP/SSH operations; cancelling a `RunCtx` closes the SSH connection; `OutputCtx`/`UploadCtx` self-bound at 2 minutes (`runCtxTimeout`, no ctx-less wrappers) with a shared 32 MiB cap on captured stdout+stderr; bounded retries (Grok mutating calls: 1 attempt); 512 MiB streamed binary cap + 16 MiB checksum cap; `ls` probes run on a fixed worker pool capped at 8 workers with 1-minute timeouts (`list`, `listProbes`); error bodies truncated to 512 bytes rune-safely (`textbound.TruncateBytes`, no manufactured U+FFFD; ntfy, GitHub-API and grok-RPC non-200 bodies all read via the one `textbound.StatusSnippet` = `ReadSnippet` + home-redact + truncate, `1f4f739`, which drains up to 1 MiB for connection reuse, §2.2); ntfy permanent poll statuses (400/401/403/404) surface at once instead of burning the address timeout, and `Retry-After` is honored on 429 or any 5xx (grok RPC and GitHub API likewise, `b7c6c50`); grok `auth.json` decode capped at 1 MiB (`de8f94d`) and the microagent config streamed under `UploadCtx`'s byte budget instead of buffered whole (`de8f94d`); subprocess captures bounded (`textbound.NewBoundedWriter`: `git` 32 MiB stdout / 64 KiB stderr, `grok cloud send` 1 MiB / 64 KiB under 2 minutes, `gh auth token` 64 KiB, `tmux` 1 MiB, `pull` bundle 2 GiB, `rm` log salvage 256 MiB, `git cat-file` replies per-query); a budget refusal is named as such, not a bare short write (`cappedWriter.overflow` → `output exceeds %d byte limit` in `OutputCtx`, 95e7ad9); ssh-agent calls bounded (45 s dial set-deadline on `SSH_AUTH_SOCK`, `internal/vm/vm.go` `auth`, deadline errors surfaced not swallowed); cancelling a local subprocess kills its process group on unix (`internal/execctx` `Command` + `Setpgid`, `05f69a2` — since `cabcfbb` the agy `tmux` client calls run through it too, still with `WaitDelay=5s` incl. Windows bounding pipe-held waits, `28a0895`); shareable errors are terminal-escape-stripped and home-collapsed (`textbound.SingleLine`/`DisplayPath`, `96df260`/`e1f1bf1`/`122968a` — CSI/OSC stripped, lone surrogates/invalid UTF-8 to `-`, renderers fall back to `-`; `SingleLine` routes through `Snippet`/`stripControlsString`, which drop BEL/BS-class controls — there is no exported `StripControls`); home collapse is boundary-aware so a `$HOME`-prefixed sibling path keeps its name (`redactHomeOnce`, `7d6fa09`), compares/redacts on NFC text so an NFD-spelled home cannot leak verbatim, and lossily replaces invalid-UTF-8 path bytes with U+FFFD (`23affbd`, `internal/textbound/display.go` `DisplayPath`/`RedactHome`); local git pins `safeGitConfig` `-c` overrides (incl. `diff.external=`, `core.attributesFile=<os.DevNull> (platform null device, `9c4e730`)`, per-driver concrete pins from local config preserving the subsection's exact case with ASCII-only folding, `GIT_CONFIG_*` env stripped) so a crafted `.git/config` cannot execute on read-only inspection (12ba10b, `ea53739`, `23affbd`; dotted driver names pinned by full name since `eb2654b`; the driver listing itself is NUL-framed since `c6d7557` (`git config --show-scope -z` over alternating scope/key\nvalue fields — a value containing a newline can no longer forge a fake local driver line, and `=` in a subsection no longer truncates the key, `internal/gitrepo/gitrepo.go` `driverOverrides`); driver enumeration is skipped only for `rev-parse`/`rev-list`/`config`/`remote`/`for-each-ref`/`cat-file` (`driverFreeSubcommand`, `f76f245`) and paid for every other/unknown subcommand (fail-safe); the `rm` work-check listing is capped at 4096 lines before any local batch-check (`maxDrainCheckLines`, `bd1be6b`, over-cap fails closed as `unchecked:`); `status` single-lines the remote run state it prints (`137f331`, `f755c13`); intermediate error prints are single-lined too (`a556b27`: `attach`/`ssh` reconnect notices, `list` warning, `drain`/`removeOne` lines, `run` rollback warnings — peer-shaped errors cannot forge log lines outside the top-level shaping in `internal/cli/cli.go`); personal-data stops: `ls` drops the ARGS column and `doctor` renders paths via `DisplayPath` and never echoes stray gauntlet args (81764b9); shareable errors redact peer-shaped values at their seams (d8dcf18 — `parseHost` names no spec, `validPubkey` single-lines the key-type token, trust UTF-8 errors via `DisplayPath`, `sessionGone` bad reply via `Snippet`); backend statuses are enum-checked at the seam (`Status.Valid`/`StatusErrOf`, 106d69a — a foreign status coerces to `Unknown` with a named cause) | Slow-loris-style hangs; error-path leakage; pasted-output disclosure | `internal/github/github.go` `downloadTo`, `maxAssetBytes`, `maxSumsBytes`; `internal/cli/cmds.go` `list`, `listProbes`, `pull`, `maxBundleBytes`, `maxLogBytes`, `localObjectsCtx`, `status`; `internal/backend/grok.go` `rpc`, `rpcAttempts`, `launch`; `internal/vm/vm.go` `runCtx`, `runCtxTimeout`, `boundedRunBytes`, `cappedWriter`, `auth`; `internal/retry/retry.go`; `internal/textbound/textbound.go` `TruncateBytes`, `ReadSnippet`, `NewBoundedWriter`; `internal/textbound/display.go` `DisplayPath`, `RedactHome`; `internal/execctx/execctx.go` `waitBound`; `internal/execctx/execctx_unix.go` `Command`; `internal/gitrepo/gitrepo.go` `GitCtx`, `safeGitConfig`, `SafeConfigArgs`, `driverOverrides`, `sanitizedGitEnv`; `internal/cli/doctor.go` `doctor`; `internal/cli/privacy_test.go`, `internal/textbound/display_test.go`, `internal/textbound/redacthome_sibling_test.go`, `internal/vm/displaypath_controls_test.go`; `internal/execctx/execctx_windows.go` |
| One-shot remote launch: `run.sh` claims a `running` marker atomically (noclobber) before gauntlet starts and `setup.sh` exits over a live tmux session/`exit-code`, tolerating a racing duplicate `tmux new-session`; a rerun before launch converges by clearing workdir debris from a clone killed halfway (no `.git`) and re-cloning, while a complete clone is kept and origin-validated; `setup.sh`
  refuses any `WORKDIR` other than `/workspace` or `$HOME/.sortie/$ID/*`
  before that `rm -rf` (`eabde34` — prefix guard under the client's
  exact pin, §2.1b); per-call unique temps remove the shared-name races a rerun could hit (upload `.sortie-upload-<rand>` in `UploadCtx`, Zig tar/staging via `mktemp` in `setup.sh`, scratch worktree index `wip-index-<rand>` in `worktreeCmd`/`wipIndexPath`); a failed `exit-code` write in `run.sh` is loud on stderr rather than a silent missing file `wait` misreports as gone | Duplicate commits/pushes/review passes on replay or racing rerun (A1-adjacent replay); corrupted interleaved uploads/downloads from concurrent reruns | `internal/remote/run.sh`; `internal/remote/setup.sh`; `internal/remote/run_idem_test.go`; `internal/remote/setup_partial_clone_test.go`; `internal/vm/vm.go` `UploadCtx`, `uploadTempPath`; `internal/cli/cmds.go` `worktreeCmd`, `wipIndexPath`, `pull_concurrent_test.go`; `internal/vm/upload_concurrent_test.go` |
| Unicode identity normalization: ssh host NFC+IDNA-folded and invalid UTF-8 rejected (`parseHost`); session `Load` rejects non-UTF-8 files and `textbound.HasControl` rejects C1/bidi/zero-width/format chars; variation selectors rejected in login user/agent (`hasVariationSelector`, `6036f54`) and Unicode-space padding judged for `Dir` absoluteness; trust-folder/workspace dedup on NFC-cleaned paths (`trustedFolderPresent`); grok TOML unquote rejects surrogate/out-of-range `\u`/`\U` escapes instead of collapsing them onto U+FFFD (`tomlUnquote` `validScalar`, `23affbd`); `DisplayPath` replaces invalid-UTF-8 bytes with U+FFFD and `RedactHome` redacts on NFC text (`23affbd`); path envs trim ASCII whitespace only, token envs trim Unicode spaces and edge format runes (`TrimEnvToken`, `6036f54`) | Look-alike host/path smuggling past `known_hosts`, session fields reaching remote shell commands, or a mangled-UTF-8 path acting on the wrong file (T9 residual same-user shaping remains) | `internal/backend/ssh.go` `parseHost`, `isASCIIHost`; `internal/session/session.go` `hasVariationSelector`, `Load`, `samePath`; `internal/backend/grok.go` `trustedFolderPresent`; `internal/backend/agy.go` `trustAgyWorkspace`; `internal/vm/vm.go` `KeyPath`; `internal/textbound/textbound.go` `TrimEnvToken`, `isFormat` |
| Release workflow: since `22a5ec2` `contents: read` at workflow level with `contents: write` scoped to the single publish job (the build/tag-check steps never see a write token), checkout without persisted credentials, actions pinned by full commit SHA — one deliberate exception since `5d58867`: the SLSA provenance reusable workflow by tag `v2.1.0` (full SHA in the workflow comment; the generator self-verifies and fails on a SHA pin) — (kept current by `.github/dependabot.yml` `github-actions` weekly, `gomod` weekly for Go-module CVE bumps); binaries built PIE with full RELRO (`-bindnow` in `LDFLAGS`, `BIND_NOW` asserted by `scripts/makefile_pins_test.py` on Linux) with pinned module fetching (`GOPROXY`/`GOSUMDB`, empty `GOPRIVATE`/`GONOPROXY`/`GONOSUMDB`/`GOEXPERIMENT`/`GOINSECURE`, `GOFLAGS=-mod=readonly`, host-pinned `GOOS`/`GOARCH`, emptied `GOAMD64`/`GOARM64`/`GODEBUG`/`GOFIPS140`, `GOWORK=off`, `SOURCE_DATE_EPOCH` honored-if-set else `0`, command-line-only `VERSION`/`LDFLAGS`, `GOENV=off` + `GO111MODULE=on` + unexported `GOROOT`/`GOTMPDIR` since `3412293` — `Makefile` header, c0f9af2/c99ccba/c677de9); `make release` without `VERSION` fails at parse time (`45f2f33`); `checksums.txt` covers every asset (`LICENSE`, `THIRD-PARTY-LICENSES.txt`, SBOM, binaries), and a failed `go list` for the licenses file fails the release instead of shipping an empty list; SBOM generation fails on a missing/unreadable `go.sum` instead of emitting a hash-less SBOM (`a67c9e0`, `scripts/make-sbom.py` `go_sum_hashes`, typed signatures, `PYTHONWARNINGS=error` in the gate) and, since `30e5649`, fails on any compiled module with no classified license or no go.sum hash instead of shipping an unusable inventory; CycloneDX SBOM published alongside the binaries (`scripts/make-sbom.py`, from `go list -deps` + `go.sum` h1: hashes — inventory, not a signature, T1 unchanged; since `1803b83` the `go list` env is rebuilt with `GOFLAGS=-mod=readonly` (only a caller-supplied `-tags=` preserved verbatim), `GOWORK=off`/`GOENV=off` pinned, so ambient tags/flags cannot widen or narrow the inventory past the shipped set); since `5d58867` the release additionally verifies `checksums.txt` against the built assets before publish (`sha256sum -c` in the `build` step, so a truncated/stale list fails the release), `Makefile` `release` fails on a module with no license file instead of a placeholder line, and a dedicated `provenance` job publishes SLSA provenance for every asset except the provenance file itself (subjects = 4 binaries + SBOM + LICENSE + THIRD-PARTY + `checksums.txt`) — provenance the client never verifies, so T1 client-side is unchanged; since `4bb6342` `make vuln` preserves `TAILCAT_TAGS` so nightly govulncheck scans the shipped tag set, not the untagged superset; CI workflow `contents: read`, `macos-15` + `ubuntu-24.04`, per-OS test-output + race-output artifacts retained 7 days (missing artifact fails the job, 87dd23a/`62833eb`), `make check` is the per-push gate (the race detector runs nightly, below, and in `make release`); a nightly scheduled race job on main (40efdea, `cron: "23 4 * * *"`, via `make race` since 87dd23a) and `make cross` for the release matrix; `make check` fails on vet/`go fix`/shellcheck/`mod-tidy` failure (each gate step's failure propagates rather than being masked by its timing echo; since `ee4b0ef` the lint/tool and python-gate steps run as parallel batches with per-step buffered output (`gate_run`/`gate_wait`) and any failure still fails the gate before the next batch, timings on `time.monotonic()` since `4560b96`; every workflow job carries `timeout-minutes` (15m CI / 20m release, `_jobs_without_timeout` in `scripts/check_workflow_shell.py`, `3507ab9` — a hung job cannot run to the 6h default); shellcheck fallback pinned `shellcheck=0.9.0-1` in both workflows) and requires `git`/`python3` (`c99ccba`), and `scripts/check_changelog.py` gates missing/content-free CHANGELOG sections in both `make check` and the release tag step (`262f795`); publish asserts the exact asset set, hides a published release to a draft before clobber-upload, reads the uploaded set back before undrafting so `update` never sees a mixed set (87dd23a, `b281bc6`) | CI credential/supply-chain exposure on B11; half-published releases | `.github/workflows/release.yml`; `.github/workflows/ci.yml`; `.github/dependabot.yml`; `scripts/make-sbom.py`; `scripts/check_changelog.py`; `Makefile` `release`, `check`, `race`, `cross` |

Single points of failure: TLS to github.com carries both release
authenticity and checksum integrity (T1); the ntfy topic alone carries
cloud-server authenticity (T2); the SSH user's account on the machine
carries every secret placed there (T3); `~/.ssh/known_hosts` carries
server authenticity for the ssh backend (`knownHosts`).

## 7. Documentation claims checked against code

- **"Latest verified release"** (README.md, `internal/cli/cli.go` usage,
  `internal/cli/update.go` comment) overstates the mechanism: verification
  is a SHA-256 match against a checksum file from the same release fetched
  over TLS — no signature anchors it to a maintainer key, and the client
  checks no signature/provenance at all (T1). Since `5d58867` the release
  workflow does publish SLSA provenance for every asset (the signed
  inventory includes `checksums.txt` itself), but nothing in
  `internal/cli/update.go` or `internal/github/github.go` verifies it, so
  it does not soften T1 for `update` users — auditors can verify it
  downstream. `SECURITY.md` now states this plainly.
- **"Secrets travel only over SSH, never through an agent's prompt"**
  (README.md) is accurate for the deploy key, microagent config, and both
  tokens (§3 secrets table). The exceptions worth naming: the ntfy topic
  and tailcat address travel outside SSH (prompt + public ntfy.sh), and the
  SSH public key travels in the prompt. The address reaching the client
  unauthenticated is T2.
- **"Nothing outside `~/.sortie/<id>/` is written on an SSH server"**
  (README.md) holds for sortie's own files apart from the named Zig
  cache (`~/.sortie/zig/`) and `~/.cache/`; tmux's own socket lives wherever
  tmux puts it, and on cloud VMs the prompt stages tailcat under a
  per-run `mktemp -d /tmp/sortie-tailcat-XXXXXX` reached via a shared
  `/tmp/sortie-tailcat-<topic>.current` symlink plus `/tmp/tc.log`
  (`d523775`; formerly fixed `/tmp/tc.tgz`/`/tmp/tc.log`,
  `internal/backend/cloud.go`). The symlink name carries the topic
  (T2) — anyone who can guess it can find the dir. On cloud VMs the
  client also touches `~/.sortie-connected` (`ConnectedFile`) on first
  connect so the agent holds the VM past the 20-minute orphan bound
  (`e47d8bb`, `internal/cli/run.go`), and the tailcat server key lives
  in that per-run dir as `tc.private.json` under `7ab8fbd`'s restart
  loop — a same-user VM workload can read it (A1/A3), but it only
  re-serves the address the client already trusts.
- **"The tailcat address is the server's WireGuard key, so the SSH host
  key is not checked again"** (`docs/architecture.md`) matches
  `internal/vm/vm.go` `dialTailcat`, but the premise (address authenticity)
  depends on topic secrecy — see T2.
- **"Checksum-verified" Zig install** (`internal/remote/setup.sh` comment):
  the SHA-256 comes from the same `ziglang.org` index as the tarball URL
  (T10), i.e. same-origin consistency. Since 87dd23a the entry is
  validated before use (URL on `https://ziglang.org/*`, shasum 64
  lowercase hex), which bounds a malformed/poisoned entry's steering
  but does not authenticate ziglang.org itself.
- `SECURITY.md` exists (created in the 2026-12-07 pass) and states the
  same-origin checksum limit, known_hosts/tailcat distinction, and
  no-isolation-on-machine facts checkable above; it publishes no
  disclosure contact and defines support as the latest tagged release
  only (§9).
- Environment trim claim (README.md Usage) was partly stale after
  80f7534: path envs (`SORTIE_SSH_KEY`, `SSH_AUTH_SOCK`, `MICROAGENT_CONFIG`,
  `XDG_STATE_HOME`) trim ASCII whitespace only, so a leading Unicode
  space stays a distinct path; backend, tokens and `--rvm-*` values
  trim ASCII whitespace only — README corrected in the same pass.
- Retry asymmetry is behaviour, not drift: GitHub GET/HEAD and the
  idempotent deploy-key `DELETE` retry, the mutating `POST /keys` create
  gets one attempt (`retrySafeDelete`, `d523775`); Grok mutating
  (`ArchiveBackgroundComposer`) calls get one attempt, reads retry
  (`internal/github/github.go` `api`; `internal/backend/grok.go`
  `rpcAttempts`).
- **Corrupt-session isolation (11b973f).** `List` skips one corrupt
  file, names every corrupt id in a joined error, and returns
  survivors; `ls` prints `warning: …` and still lists; `Resolve` by
  repo ignores corrupt files; explicit-id `Load` still fails strict;
  `rm --all` fails closed on the joined error (`internal/session/session.go`
  `List`; `internal/cli/cmds.go` `list`, `removeOne`).
- **Secrets-in-prompt claim vs boot terminal (checked 2026-12-08).**
  README/SECURITY ("secrets never through an agent's prompt") still holds
  for every secret value: the boot terminal (`eaa886e`) carries only the
  same topic + public key + pinned-download block as step 1, base64-wrapped.
  The new nuance is persistence, not content: that block now also lives
  provider-side in the repo's personal Grok environment until restored,
  outside any single prompt, and runs at boot with no agent turn
  (§5-B3/B4). A failed restore warns and leaves it armed (§6) the
  threat model now names rather than the README claim contradicting.
- **"Nothing outside `~/.sortie/<id>/` on an SSH server" vs cloud settings.**
  `GIT_SSH_COMMAND` export (`82cfd99`) and `commit.gpgsign`/`tag.gpgsign`
  off (`03eb3ba`) write repo-local git config inside the checkout and an
  env var for gauntlet's own pushes; neither widens the named exceptions
  (Zig cache, `~/.cache`, cloud `/tmp` staging, `~/.sortie-connected`,
  plus step 2's system-wide/`~/.profile` dependency installs by the
  *agent*, `a714ec6`). The `~/.profile` install is the one genuinely
  broader write and it is the deviating-agent surface (A3), not a claim
  this code makes.
- **`ls` versions are read, not recorded-at-launch only (`8cb0a0f`).**
  Any doc implying the GAUNTLET/MICROAGENT columns are the launch-time
  tags is stale for running sessions: `refreshVersions` overwrites them
  from the machine's `--version` output (shape-gated, §6) so an
  in-place `bin/gauntlet update` shows through; a silent machine keeps
  the launch values. The session file remains the record either way.
- **Relative key path refusal now enforced in dial paths (`3a4adc5`).**
  Earlier text said callers "must check `KeyPathErr` first"; the key-read
  sites (`fileKeySigner`, `auth` file half) now enforce it themselves and
  skip the file half (agent keys may still answer on ssh), so a
  cwd-relative `SORTIE_SSH_KEY` cannot silently read a planted key from the
  launch directory on any path. `doctor`/`prepare` still check up front. A cloud
  `--force` forget now fsyncs the `unreachable:` evidence record
  before deleting session state, like ssh (`removeOne`); `ls` prints
  `unreachable:` rows in grey for any backend.
- **`ls`/`doctor` personal-data stops (81764b9).** `ls` no longer prints
  gauntlet args (ARGS column removed; ARGS stay only in the 0600/0700
  session file, `internal/cli/cmds.go` `list`), `doctor` renders key/config
  paths via `textbound.DisplayPath` (`~/…` or trailing components only; ) and names
  stray gauntlet args without echoing them (`internal/cli/doctor.go`
  `doctor`, `internal/textbound/display.go` `DisplayPath`; tests `privacy_test.go`,
  `display_test.go`). `DisplayPath`/`RedactFSErr` now live in
  `internal/textbound` (`c9ca080`), one home-collapse rule shared by
  `vm`, `session` and `backend`. T9's plaintext-at-rest exposure remains; the
  pasted-output exposure does not. Since 11b973f `ls` also isolates a
  corrupt session file instead of aborting the whole listing — valid
  sessions stay operable; exact-ID commands still fail on the bad file
  (`internal/session/session.go` `List` skips it and names it in a
  joined error; `ls` warns and lists survivors).
- **ntfy conflict is now prompt (15a384a).** `WaitAddress` returns
  `ErrConflict` at once instead of polling to the address timeout
  (`internal/ntfy/ntfy.go` `WaitAddress`, `poll`, `ErrConflict`), and topic
  entropy failures are errors, never a zero topic (`NewTopicFrom`;
  `NewTopic` returns that error — there is no panic path;
  `internal/backend/cloud.go` `provisionCloud` aborts on a
  seeded-reader error). The lone-fake-address race (T2) is unchanged.
- **Truncation and bounded capture (3888a82, 521659b; 72654ed, 28dd8b9,
  48e765f).** Rune-safe 512-byte truncation is
  `internal/textbound/textbound.go` `TruncateBytes` (strips C0/C1 controls
  except tab and bidi/format runes via shared `isFormat`, 2eac05c/48e765f)
  and non-200 bodies on all three clients (GitHub API, grok RPC, ntfy) are
  read via `textbound.ReadSnippet` (drain up to 1 MiB for connection reuse;
  the GitHub asset-download error path now does the same,
  `downloadStatusError`). Display snippets
  (`textbound.Snippet`) replace controls/CR/bidi with U+FFFD; parsers must
  not consume them — grok launch parses raw output via `textbound.LastLine`
  (48e765f). Subprocess captures are bounded via
  `textbound.NewBoundedWriter` (`git`, `gh auth token`, `grok cloud
  send`, `tmux`, `pull` bundle, `rm` log salvage at 256 MiB,
  `cat-file` replies — §1 T11), the shared 32 MiB `OutputCtx` budget is
  race-free (`byteBudget` atomic counter, 28dd8b9), and the release cache
  is pruned to the two newest versions per repo (`pruneReleaseCache` in
  `internal/github/github.go` `FetchLatest`), so a
  compromised/fat-finger fetch cannot accumulate binaries unbounded.
  The release tag is confined to one safe path component before any
  cache join (`validReleaseTag`, 2eac05c) and the checksums BOM is
  stripped (`checksumFor`, 48e765f); `wait` refuses a corrupt exit-code
  file (non-numeric, negative, or >255 — `256` would truncate to
  success, f673366, `internal/cli/cmds.go` `wait`).
- **Concurrent-rerun convergence (521659b, 31f0354; 40ab044, 28dd8b9).**
  Shared mutable state a racing rerun could corrupt now uses per-call
  unique temps or a lock: uploads (`uploadTempPath`), Zig install
  (`mktemp` in `internal/remote/setup.sh`), worktree scratch index
  (`wipIndexPath`), provider trust files (`acquireTrustLock` in
  `internal/backend/trustlock.go`, whose release now removes only its
  own lock inode — `fileIdentity` dev+ino, 28dd8b9), and the
  `--force` dropped-work evidence file (unique temp + rename,
  `writeDroppedWork`, 28dd8b9). agy `Status`/`Release` no longer report
  a broken tmux as stopped/released (`tmuxAbsent` — only exit 1 is absence);
  agy launch converges over its own live tmux session on rerun
  (`has-session` verify, 40ab044); grok `Release` reconciles by status
  before archiving (40ab044; proven-live-only + `Unknown` fail-closed,
  `0561cd3`/`c162fff`); grok trust appends repair a torn trailing section
  via temp+rename rewrite (`dropTornTrustSection`, `f83e7b4`); `pull` mints a deterministic wip commit
  (fixed committer date, 40ab044). Rollback wipe and upload-temp cleanup
  are now `RunCtx`-bounded (`rollbackTimeout`, `runCtxTimeout`) instead
  of an unbounded background-ctx run (now `RunCtx` on the caller ctx).
- **Git hardening + process-group cancellation (12ba10b, 05f69a2; drivers `ea53739`, pipe bounds `28a0895`).** Every local `git` invocation pins `safeGitConfig` `-c` overrides (`internal/gitrepo/gitrepo.go`): `fsmonitor=false`, pager `cat`, hooks `<os.DevNull>`, ssh `-oBatchMode=yes`, credential helper empty, `protocol.allow=user`, `diff.external=` cleared, `core.attributesFile=<os.DevNull> (platform null device, `9c4e730`)`, plus per-driver concrete overrides enumerated from local-scope config (`driverOverrides` — `filter.*.clean`/`smudge`/`process`, `diff.*.textconv`/`command`, `merge.*.driver`; global/system LFS preserved) under a `GIT_CONFIG_*`-env-stripped child (`sanitizedGitEnv`) — inspecting a hostile clone cannot execute `.git/config`-named commands. `SafeConfigArgs` shares the static prefix with the one direct caller (`localObjectsCtx`, driver-free). Local `git`/`gh`/`grok` run through `internal/execctx` (Unix: own process group, cancel SIGKILLs the group so credential-helper grandchildren cannot outlive the call holding its pipes; `WaitDelay=5s` bounds escaped pipe-holders; Windows: child-only + same `WaitDelay`). The agy `tmux` launch was the documented exception (plain `exec.CommandContext` because tmux daemonizes); since `cabcfbb` it and `tmux()` run through `execctx.Command` — group-kill covers the client/helpers, `tmuxWaitDelay` bounds the pipe wait, the daemonized server is untouched. Since `c231860`, driver names containing `=` ride `GIT_CONFIG_COUNT` env pins (a `-c filter.a=b.clean=cat` would set `filter.a`); `scripts/sortie-git-safe.sh` pins the same class via an `mktemp` pins file applied by direct assignment, never `eval`.
- **TOML quoting + settings fidelity (4d2281e).** The grok trust key is written with `tomlQuote` (TOML escapes; Go `%q` hex/vertical-tab forms would make a TOML parser reject the whole `trusted_folders.toml` for a repo path containing U+0001/U+000B) and read via `tomlUnquote`; agy settings decode with `UseNumber` so unrelated integers beyond 2^53 survive byte-exact.
- **Derived cloud public key (cd9fc5d, c9ca080).** Launch and `doctor` derive the authorized line from the private key (`vm.FileKeyPubAndErr`, one load — the `vm.FilePubKey` name is deleted); the sibling `.pub` is never trusted for launch, only warned on when it disagrees. `DisplayPath` / `RedactFSErr` have one home (`internal/textbound/display.go`; the `vm` aliases were dropped `f68d39e` — callers use `textbound.` directly, `session` wraps via `storeDirErr` in `internal/session/session.go`; there is no `displayDir` helper): home-collapsed (boundary-aware since `7d6fa09` — a `$HOME`-prefixed sibling keeps its name), NFC-compared, trailing components elsewhere, single-line shaped.
- **Single-line terminal shaping (96df260).** Top-level errors, `step` lines, `update`/`doctor`/`grok` messages render via `textbound.SingleLine` — a hostile release tag, version string or remote error cannot inject a forged second log line, CR-repaint or bidi-spoofed path into pasted output. Parsers keep raw text (`LastLine`).
- **No-follow credential reads + symlinked update target (ccdf1aa, cabcfbb; grok token 2b03014).** SSH key (`readCappedKey`, 1 MiB `maxKeyBytes`), microagent config, and the grok session token `~/.grok/auth.json` (`grokToken`, `internal/backend/grok.go`) now read via `textbound.OpenNoFollowRegular`; a symlinked/non-regular final component is refused. `update` refuses a symlinked binary/`.prev` (`refuseSymlinkDst`). Trust/settings reads capped (1 MiB `readCappedFile`). `checkMicroagentConfig` (`internal/cli/run.go`) opens no-follow too (95eacca), so launch preparation and `doctor` predict install's upload refusal exactly instead of passing a symlinked config that failed only after provisioning.
- **Missing-home fail-fast (f9003a0).** No home + no absolute `XDG_STATE_HOME` refuses at startup (`session.StateDirErr`) instead of a temp-dir store; default key/config with no home refuses; agy log refuses a relative `XDG_CACHE_HOME` (`agyLog` errors).
- **Grok env equality hardened (f42c89d).** `sameJSON` requires exactly one JSON document per side, numbers compared in normalized decimal form (`internal/backend/samejson_number.go`); huge-exponent inputs cannot wedge a launch.
- **Build pinning (d639af8, 2a55e3b).** `make` re-derives `GOMODCACHE` from the toolchain default (ambient value is trusted without a `go.sum` re-hash); Linux binaries link full RELRO (`-bindnow`, pinned by `scripts/makefile_pins_test.py`).
- **Fuzz entry points exist** for the parsers that gate dial/host/session
  identities (e.g. `FuzzParseHost` in `internal/backend/fuzz_test.go`,
  `FuzzParseGitHubRemote` `internal/gitrepo/fuzz_test.go`,
  `FuzzStoreLoad` `internal/session/fuzz_test.go`, `FuzzCompareVersion`
  `internal/cli/fuzz_test.go`, `FuzzSafeDownloadURL` (fuzzes `urlAllowed`;
  the name predates `50c6b91`'s wrapper deletion, the target is live) +
  `FuzzChecksumFor` `internal/github/fuzz_test.go`,
  `FuzzParseRetryAfter` `internal/retry/fuzz_test.go` — the last three
  added dae5e3c), plus the untrusted-text sanitizers (`FuzzTruncateBytes`
  + `FuzzBoundedWriterAndSnippet` `internal/textbound/fuzz_test.go`,
  whose seed corpus pins two synthesized-control-rune regressions in
  `stripControls`/`stripANSI`) and the address poll (`FuzzPoll`
  `internal/ntfy/fuzz_test.go`), plus `FuzzTomlTrustKey`
  (`internal/backend/fuzz_toml_test.go`) and `FuzzReleaseTag`
  (`internal/github/fuzz_release_test.go`), both e8eee3d, for the
  TOML trust-key quoting and release-tag confinement, plus
  `FuzzValidPubKey` (`internal/backend/fuzz_pubkey_test.go`, the
  prompt-safety prompt-line gate) and `FuzzRenderVarsQuoting`
  (`internal/remote/fuzz_test.go`), both `4f73b85`, plus since the last
  sync `FuzzSameJSON`, `FuzzLastLine`, `FuzzGrokStatusErr`,
  `FuzzParseGitIdentity`, `FuzzDriverOverrides` (incl. `=`-names), and
  the shared `internal/version` Parse/Compare tests; `ParseGitHubRemote` also refuses `.`/`..`
  owner/name components the session validator would reject. These are
  regression harnesses, not a mitigation claim beyond coverage.
- **Simulation seams stay out of production wiring (f279432).**
  `App.Now`/`TopicReader`/`KeyReader`/`Sleep`
  (`internal/cli/cli.go`) default to real time and `crypto/rand`;
  `Main` constructs `App` with none of them set. A seeded reader would
  make topics/deploy keys predictable — the contract is documented on
  the fields, and no production path sets them. `Sleep` mirrors into the
  GitHub client (`WithSleep`), SSH-dial (`vm.DialSleep`) and grok-RPC
  (`backend.SetRPCSleep`), the trust-lock clock/sleep (`backend.SetLockClock`, mirrored from `App.Now`/`App.Sleep` at `dispatch` like `SetRPCNow`), and `vm.Attach`'s reconnect pause (via `vm.DialSleep`) retry/wait backoffs at `dispatch`; nil everywhere in
  production keeps the real timers.
- **Grok provision reruns adopt the recorded agent (deb113e).**
  `provisionCloud` returns at once when agent and address are already
  recorded, and `launchAt` returns at once when `s.Agent` is set, so a
  retry after an ambiguous failure neither spawns a second
  `grok cloud send` (no dedup key; counts against the plan limit and
  orphans the first VM) nor waits on a fresh topic
  (`internal/backend/cloud.go` `provisionCloud`;
  `internal/backend/grok.go` `launchAt`;
  `internal/backend/grok_launch_idem_test.go`). Residual A4 stands:
  this only converges retries of a recorded session; nothing caps
  distinct launches.
- **`rm` rejects a malformed ID as a usage error (3a9e9f5)** before
  resolving any session (`session.ValidID`, `internal/cli/cmds.go`
  `remove`; `internal/session/session.go` `ValidID`).
- **CLI exit/stream/help corrections (8476d6f).** `ssh` maps a remote
  `ExitStatus` to the process exit code only when 0–255 on both paths
  (interactive `Interactive` and piped `streamCmd`); out-of-range is
  an error (same truncation class as the corrupt-`wait` refusal above,
  `internal/cli/cmds.go` `ssh`). Unknown `-`-flags on
  `attach`/`logs`/`status`/`pull`/`ls`/`version`/`help` and `--rvm-help`
  winning over the host/backend cross-check run nothing
  (`internal/cli/cli.go` `dispatch`, `parseRunFlags`). Empty `ls`
  prints `no sessions` on stdout, not stderr (`internal/cli/cmds.go`
  `list`). No new entry point; `help [COMMAND]` was already inventoried
  in §2.1.
- **Backend↔transport pairing enforced in the session model (56e93f3).**
  `validate` rejects a session whose transport is not the one its
  backend provisions (`validTransportForBackend`: `ssh`↔`TransportSSH`,
  cloud backends↔`TransportTailcat`, empty transport only with empty
  addr for legacy minimal files), and `authFor` now switches explicitly
  per transport and errors on unknown values instead of falling through
  to agent keys (`internal/session/session.go` `validTransportForBackend`;
  `internal/vm/vm.go` `authFor`; `internal/session/transport_backend_test.go`,
  `internal/vm/transport_auth_test.go`). A crafted file can still be
  internally consistent and wrong (T9) — pairing only removes the
  contradictory-pair class where dial and lifecycle disagree.
- **Masked errors surfaced; overflow and parent-cancel named (95e7ad9).**
  A `grok cloud send` that created an agent but exited nonzero now
  reports the exit instead of falling through to "no agent id"
  (`internal/backend/grok.go` `launchAt`); a missing upstream wraps
  its `git` cause (`internal/gitrepo/gitrepo.go` `CheckCtx`); `OutputCtx`
  names a budget refusal (`output exceeds %d byte limit`,
  `cappedWriter.overflow` in `internal/vm/vm.go`) instead of a bare
  short write; `WaitAddress` keeps caller cancellation `errors.Is`-visible
  via the parent context, so Ctrl-C still maps to 130, not a generic
  timeout (`internal/ntfy/ntfy.go` `WaitAddress`, `parent.Err()`).
  No new boundary; error-path truthfulness only.
- **Atomic publish; Zig index validation; prompt gating (87dd23a).**
  Release publish asserts the four binaries plus `checksums.txt`,
  `LICENSE`, `THIRD-PARTY-LICENSES.txt`, and the SBOM exist, hides any
  already-published release back to a draft before `upload --clobber`
  (which deletes-then-uploads per asset), uploads the explicit
  eight-asset list, reads the set back and compares it exactly, and
  only then writes title/notes and undrafts (`b281bc6`; the earlier
  `87dd23a` order edited notes before upload and clobbered live assets
  in place, so a mid-upload failure exposed a torn set), so `update` cannot observe a mixed
  asset set (`.github/workflows/release.yml` Publish step;
  `internal/github/release_workflow_test.go`). The Zig
  index entry is validated before fetch (`https://ziglang.org/*` URL,
  64-hex lowercase shasum, `internal/remote/setup.sh`), and the cloud
  prompt stages tailcat in a per-run `mktemp` dir, fails loudly when
  no address appears, and gates step 2 on step 1 success
  (`internal/backend/cloud.go` `cloudPrompt`). CI's `make race` target
  is now the single race invocation locally and nightly
  (`-race -count=1`) and a missing test-output artifact fails the job
  (`Makefile` `race`; `.github/workflows/ci.yml`).
- **Rerun safety, TOML/settings fidelity, clock/concurrency hardening
  (d523775, 4d2281e, 319b3d2, 9331e83, 3eb9ad8, 122968a, 262f795).**
  The cloud prompt (above) converges on rerun instead of clobbering a
  live server; `DeleteDeployKey` retries its idempotent DELETE
  (`retrySafeDelete`); grok trust paths emit valid TOML escapes
  (`tomlQuote`/`tomlUnquote`) so a control-char path cannot poison
  `trusted_folders.toml`; agy settings preserve unknown numbers/
  values verbatim (`json.RawMessage`) instead of float-rounding them;
  session `Created` normalizes to UTC on save/load (`normalizeCreated`)
  with display age clamped at zero (`sessionAgeAt`; no `monotonicNow`
  exists); the trust-lock stale break re-stats `(dev,ino)`
  before removing; `textbound.Writer` serializes concurrent ssh
  stdout/stderr copies; sync/cancel errors in agy/grok trust writes
  and ssh/tmux paths are surfaced, not swallowed; settings/host/key/
  display Unicode boundaries reject format chars and empty DNS
  labels; `tmux` session targets use the `=` exact-match prefix
  (`internal/backend/agy.go` `launch`, `12ba10b`) so a same-prefix
  repo cannot be mistaken for the target. The changelog gate
  (`scripts/check_changelog.py`) now requires content lines, not
  just a heading, in both `make check` and the release tag step.
  Fuzz coverage grows with `FuzzReleaseTag`
  (`internal/github/fuzz_release_test.go`) and `FuzzTomlTrustKey`
  (`internal/backend/fuzz_toml_test.go`); the cache prune now orders
  by numeric version (`version.Compare`, `319b3d2`) not lexically.
- **Repo-local git config pinned; local subprocess groups killed
  (12ba10b, 05f69a2; drivers/env `ea53739`, `WaitDelay` `28a0895`).**
  Every local `git` call pins `-c` overrides
  (`safeGitConfig`/`SafeConfigArgs`: fsmonitor off, pager cat, hooks
  `/dev/null`, ssh BatchMode, credential helper cleared,
  `protocol.allow=user`, `diff.external=` cleared,
  `core.attributesFile=<os.DevNull> (platform null device, `9c4e730`)`) plus per-driver concrete overrides
  from local-scope config, under a `GIT_CONFIG_*`-env-stripped child,
  so a hostile clone's `.git/config` executes
  nothing on mere inspection; the one outside caller (`cat-file` in
  `localObjectsCtx`) reuses the static prefix. `internal/execctx`
  `Command` puts local subprocesses in their own group and SIGKILLs
  the group on cancel (unix), so `git` grandchildren holding pipes
  cannot outlive the call; `WaitDelay` (5s, also Windows/`tmux`)
  bounds the wait when a descendant escaped the group — `tmux` stays
  outside `execctx` (daemonizes).
  `run.sh` keeps the pane on the validated login shell, else the
  running bash (`$BASH`, `158adb6` — never `$0`, the script path),
  instead of re-resolving `bash` on a prepended PATH (`dbecc2d` also
  `#!/usr/bin/env bash` shebangs); `ssh` exit mapping is one helper (`exitCodeForRemote`,
  `ba997c4`).
- **Build/gate pinning (c99ccba, a67c9e0, 62833eb).** Ambient
  `VERSION`/`LDFLAGS`/`GOOS`/`GOARCH`/`GOEXPERIMENT`/`GOINSECURE`
  can no longer alter `make build` (host-pinned GOOS/GOARCH,
  emptied experiment/insecure, command-line-only version/ldflags);
  `make check` fails on `vet`/`go fix`/`shellcheck`/`mod-tidy -diff` failure,
  requires `git`/`python3`, runs `PYTHONWARNINGS=error` SBOM tests
  and the changelog gate; `make race`/`test` keep per-OS artifacts
  with `if-no-files-found: error`. SBOM generation fails on a
  missing `go.sum` instead of emitting a hash-less inventory.
- **Shareable-path rendering consolidated (c9ca080, e1f1bf1,
  ce2442c).** `DisplayPath`/`RedactFSErr` moved from `vm` to
  `textbound` (one home-collapse rule);
  key-file errors collapse `~` too; `SingleLine` strips terminal
  escapes (CSI/OSC) and maps invalid UTF-8/lone surrogates to `-`
  (`96df260`).

- **Unicode case/normalization preserved at boundaries (23affbd).** Git
  driver subsections are case-sensitive: `driverOverrides` now keeps the
  listing's exact spelling in the `-c` override key (the old lowercasing
  missed every mixed-case driver, e.g. `filter.EvilDrv.clean`) and folds
  only family/suffix/env names ASCII-only (`asciiEqualFold`/`asciiUpper`
  — Unicode folding must not invent a Turkish-İ/ß match git
  would not make). `tomlUnquote` rejects surrogate/out-of-range
  escapes instead of emitting U+FFFD and collapsing two paths onto one.
  `DisplayPath` lossily replaces invalid-UTF-8 bytes with U+FFFD and
  `RedactHome` redacts on NFC text, so an NFD-spelled home (macOS) cannot
  leak verbatim past an NFC `$HOME`. `GitCtx` output keeps a trailing
  newline only — no `TrimSpace` rename of edge-space paths/branches.
- **Driver-free git fast path (f76f245).** `GitCtx` skips the
  `git config --list` driver enumeration only for
  `rev-parse`/`rev-list`/`config`/`remote`/`for-each-ref`/`cat-file`
  (`driverFreeSubcommand`/`gitSubcommand` in `internal/gitrepo/gitrepo.go`),
  which resolve refs/ids or read objects and invoke no
  filter/textconv/merge driver; `status`/`diff`/`add`/`log` and anything
  unknown default to the listing (fail-safe). Static `safeGitConfig`
  pins apply on every call regardless.
- **Swallowed close/writer errors surfaced (b9e0d56).** Trust-file,
  settings, session-save, log-salvage, dropped-work and `update`
  temp-copy paths join the `Close` error with the write error instead of
  discarding it; `tmux` surfaces a bounded-writer refusal on the success
  path too; grok trust repair now syncs the directory after rename
  (`textbound.SyncDir`, one home in `internal/textbound/display.go` since
  `60df808` — formerly `textbound.SyncDir`, `b9e0d56`). No new boundary; error-path durability
  only.
- **Shared release fetch; bounded drain check (bd1be6b).** `update` shares
  one validated `latestRelease` document with the download
  (`FetchRelease`/`fetchRelease` re-validate the tag) instead of two
  `releases/latest` fetches that could race two documents.
  `internal/github/github.go` `downloadStatusError` now reads via
  `textbound.ReadSnippet` like the other three clients. The `rm` work
  check caps the remote listing at 4096 lines (`maxDrainCheckLines` in
  `internal/cli/cmds.go` `drain`): over the cap is a failed check
  recorded `unchecked:`, before any local batch-check spawns per line.
- **SBOM fails on unclassified modules (30e5649).** `scripts/make-sbom.py`
  returns nonzero when any compiled module has no classified license or
  no go.sum hash, rather than shipping an inventory a scanner cannot use.
  Hermetic fixture tokens/`gh` stubs (`3521025`, `30e5649`) and dead-wrapper
  deletion (`fd0ca96`; any deleted Unicode-space helper is gone — no
  `hasUnicodeSpace` symbol remains to cite) change no security boundary.
- **Durable `rm` logs dir; update rollback copy (d42eb6d).** Both `rm`
  paths create/tighten `logs/` through `ensureLogDir`
  (`internal/cli/cmds.go`): 0700, plus `textbound.SyncDir` on each newly
  created ancestor, so a first-ever salvage/`ID.dropped` record cannot
  roll back on power loss after the machine copy is wiped.
  `replaceFile` (`internal/cli/update.go`) hard-links the replaced
  binary to `<binary>.prev` (one generation, stale removed first;
  since `bcd3297` a link failure fails closed — dst intact, no
  install without the rollback copy — and the link is directory-
  fsynced before the rename) before the rename,
  so a bad release rolls back locally without a re-download; the
  `update` message names it (`internal/cli/update_prev_test.go`).
  `60df808` then moved `SyncDir` to `session` (later returned to `textbound`) and `HomeDir` to
  `textbound` (one home each, `internal/session/session.go`,
  `internal/textbound/display.go`); no boundary change — the earlier
  `b9e0d56` bullet's `textbound.SyncDir` home was restored.
- **Remote-bounded drain check; negative key IDs; verified publish
  (66fc06d, 12fa619, b281bc6).** The `rm` work check now asks the
  machine for `git log -n <maxDrainCheckLines+1>`, bounding the SSH
  transfer itself (one extra line proves overflow → `unchecked:`)
  instead of streaming an unbounded history to the client-side cap.
  `validate` rejects a negative `DeployKeyID` (readers test `!= 0`).
  The release Publish step hides a published release to a draft before
  `--clobber`, uploads the explicit asset list, reads the asset set
  back and compares exactly, and only then writes notes/undrafts
  (`.github/workflows/release.yml`; `internal/github/release_workflow_test.go`) —
  superseding the `87dd23a` order recorded above.
- **Parser fuzzing (`57fbb3f`).** `FuzzWithBootTerminal` (`internal/backend/fuzz_grokenv_test.go`) oracles the grok env splice over provider-shaped JSON, and `FuzzParseGitIdentity` (`internal/cli/fuzz_identity_test.go`) oracles the NUL-framed `git config` identity parse (a malicious `.git/config` must not smuggle a forged `user.email` line inside `user.name` past the framing; seeds run as unit tests, no corpus committed).
- **Prompt URL validation + repo escaping + API cap (578cf5f).**
  `cloudPrompt` validates `validPromptBase`/`validPromptTopic` before
  splicing them into the VM shell block, and every `/repos/` path goes
  through `repoEscaped` with API JSON capped at 4 MiB
  (`internal/backend/cloud.go`, `internal/github/github.go` `api`) —
  bounds a future config-driven prompt base or a crafted repo string;
  no live production value changed shape.
- **Dotted git driver names (eb2654b).** `driverOverrides` now treats
  everything between first and last dot as the driver name
  (`filter.a.b.clean` for driver `a.b`), each component a bare token,
  and pins `-c filter.a.b.clean=cat` — requiring exactly three parts
  previously left every dotted driver's command live
  (`internal/gitrepo/gitrepo.go` `driverOverrides`).
- **Cloud orphan self-release; agy refusals from its log (e47d8bb).**
  The hold loop ends the turn 20 min after tailcat start unless
  sortie touched `~/.sortie-connected` (`ConnectedFile`/
  `orphanAfter`, `touch` in `internal/cli/run.go` `start`) — closing
  the local agy CLI does not end the remote turn, and 14 probe
  conversations had held the 15-environment cap for hours (T11/A4
  quota leak, now bounded for never-connected launches). `agy launch`
  passes `--log-file <cache>/sortie/agy/<id>.log` (0700 dir) and
  `Status` scrapes it for `RESOURCE_EXHAUSTED`/`Failed to send
  message`; `Release` removes it (`internal/backend/agy.go`
  `agyLog`, `Status`, `Release`). The agy agent declining the prompt
  is now named in the timeout error (`9539e50`, `agy.go` `launch`).
- **Relative path envs refused (4e5c2a0).** A relative `XDG_STATE_HOME`
  fails store-backed dispatch (`StateDirErr` in `internal/cli/cli.go`
  `dispatch`) and FAILs `doctor`'s session-state line; relative
  `SORTIE_SSH_KEY`/`MICROAGENT_CONFIG` are likewise refused
  (`KeyPathErr`/`checkMicroagentConfig`) instead of resolving against
  the cwd or silently falling back to a different store than the
  operator named. (Recorded in §2.1 when it landed; journal entry
  here completes the §7 trail.)
- **Update `.prev` rerun-intact; proxy-only fetch + SBOM union;
  gate pinning; govulncheck nightly (c2b02e7, 8b4d4b6, 8b16ccd,
  569f511).** `replaceFile` detects dst already holding the new bytes
  (`sameFileBytes`) and leaves a prior `.prev` untouched instead of
  overwriting the rollback copy with the new binary itself
  (`internal/cli/update.go` `replaceFile`). Module fetching is pinned
  to `proxy.golang.org` with `GOPROXY`/`GOSUMDB` and empty
  private/host overrides in the `Makefile` header env block, and the
  SBOM unions `go list -deps` over every release target instead of
  host-only modules (`scripts/make-sbom.py`). `make check` gates
  `go fix -diff`, py-compile and `shellcheck --norc` (a stray
  `.shellcheckrc` cannot silently disable checks). `make vuln`
  (pinned `golang.org/x/vuln/cmd/govulncheck` via
  `internal/tools/govulncheck.go`) runs nightly in CI, not in the
  per-push gate — deps-review owns the CVE inventory; the boundary
  here is only that the scan exists and is pinned.
- **Saved tailcat key + restart loop (7ab8fbd).** See §3 boundary 3:
  `tc.private.json` (`genkey --fixed-region`) under a `setsid` loop,
  rerun stops the dead supervisor's group first
  (`internal/backend/cloud.go` `cloudPrompt`). Sessions started
  before it keep ephemeral keys. `attach` now prints a connecting
  line before the multi-minute dial retries (`internal/cli/cmds.go`
  `attach`) — availability signalling, no boundary change.
- **Exclusive session reservation (9539e50, via dc11f4d).** Launch
  reserves the session ID with `SaveNew`'s atomic link and retries
  the next second on `ErrExists` (`internal/cli/run.go` `start`,
  `internal/session/session.go` `SaveNew`) instead of probing
  `Exists` then `Save` — two same-second launches no longer share an
  ID/state file (the `Create` helper from `9539e50` was dropped in
  the `dc11f4d` merge in favour of this local `SaveNew` path).
- **Post-b281bc6 hardening (9e41898–2ee4da7).** Download-URL allowlist
  collapsed to one policy (`urlAllowed`/`safeParsedDownloadURL`,
  `trustedParsedURL` for test seams; `50c6b91` deleted the
  `trustedURL`/`safeDownloadURL` wrappers — citations to them are stale).
  BOM/grapheme/Unicode env-padding handling (`7f7baf5`), `--` terminator
  in hand-parsed subcommands (`0a3ecbf`), invalid-UTF-8 display
  replacement + branch validation (`af04235`), samePath gone-path
  correction (`7e5e0cb`), torn grok trust-section repair (`f81ccf8`),
  and trust-lock/attach clock-sleep wiring (`1e9c3c5`).
- **Pinned remote fetches; SLSA provenance; fail-on-missing-license
  (5d58867).** The Zig index/tarball curls in `setup.sh` and the
  tailcat download in `cloudPrompt` now pin
  `--proto '=https' --tlsv1.2`, so a redirect cannot downgrade the
  scheme or leave the pinned host ahead of the digest/URL checks
  (`internal/remote/setup.sh`; `internal/backend/cloud.go`). The
  release `build` step verifies `checksums.txt` against the built
  assets (`sha256sum -c`) and emits SLSA subjects; a new `provenance`
  job (`slsa-github-generator` v2.1.0 — tag-pinned, the one exception
  to full-SHA action pins, its SHA in the workflow comment because
  the generator fails on a SHA pin) publishes provenance for every
  asset except the provenance file itself
  (`.github/workflows/release.yml`). `Makefile` `release` now fails
  when a module ships no license file instead of writing a
  placeholder. Client-side T1 is unchanged: `update` verifies no
  provenance (see T1/§7 first entry).
- **Persisted ntfy topic converges provision reruns (d6c89f7).**
  `provisionCloud` stores the topic (`Session.Topic`) in the 0600
  session file before launching the agent (via `Env.Persist` =
  `Store.Save`) and reuses it on a mid-provision rerun (agent
  recorded, address not yet) instead of minting a fresh topic nobody
  posts to or launching a second agent; it clears the topic once
  `Addr` is recorded (`internal/backend/cloud.go` `provisionCloud`;
  `internal/backend/provision_topic_idem_test.go`). Session `validate`
  requires the persisted shape `sortie-` + 32 lowercase hex
  (`validTopic`, `internal/session/session.go`), so a crafted file
  cannot route the wait/prompt at an attacker-chosen topic (T9).
- **Shipped-tag vuln scan; derived changelog gate (4bb6342).**
  `make vuln` now preserves the exported tailcat omit tags
  (`GOFLAGS=-mod=readonly -tags=$(TAILCAT_TAGS)`), so govulncheck
  scans the shipped binary's module set rather than the untagged
  superset (`Makefile` `vuln`). `make check` derives the changelog
  version from the latest `## X.Y.Z` heading instead of a hardcoded
  `0.1.1`, so the gate cannot silently check a stale section
  (`Makefile` `check`; §2.1).
- **Dead wrappers/duplicate helpers removed (e98f2f9).** One `IsHex`
  home in `internal/textbound/textbound.go` (session `Base` 7..64 and
  the 40-char SHA filter share it; `internal/session/session.go`
  `isHex`, `internal/cli/cmds.go`); deleted `vm.HasFileKey` (callers
  use `FileKeyPubAndErr`), the `rpcStatusError`/`pollStatusError`
  `HTTPCode` wrappers, `GitHub.Top` and `ntfy` wrappers with no
  production caller. No boundary change; cited symbols in this model
  re-verified still present.
- **Unicode-space unification (6036f54).** `TrimEnvToken` now trims
  invisible format runes at token edges (ZWSP/ZWNJ/bidi/BOM class
  via `isFormat`), not Unicode spaces plus one BOM, so a pasted
  `ssh<ZWSP>` backend name folds like the plain spelling while an
  interior format rune still makes a distinct token
  (`internal/textbound/textbound.go` `TrimEnvToken`). `TERM`
  validation rejects interior Unicode spaces (`hasBadTermChars`,
  `internal/vm/vm.go`). Session `Dir` absoluteness is judged past
  Unicode-space padding, and `User`/`Agent` reject variation
  selectors (`hasVariationSelector`, `internal/session/session.go`)
  matching `parseHost`'s login rule, so a persisted VS-bearing login
  fails at load, not cryptically at dial (T9/T12).
- **Post-`6036f54` hardening synced (`930d643`–`c6fc993`).** Foreign-session
  refusal at load (`openSessionFile`, unix regular/≤0600/uid/no-follow;
  Windows symlink only) narrows T9 to same-user crafting; `fcb62ca` caps the
  buffered read at 1 MiB. Relative `SSH_AUTH_SOCK` refused (`AgentSockErr`,
  ssh `prepare`/`doctor` + `auth()` dial guard; cloud ignores it), closing the
  cwd-relative agent path in T12. `TERM` interior Unicode spaces and branch
  format/C1 runes now fail their gates (`818048d`, shared `HasControl`,
  `3fa73d4`). Stalled-run bounds: `setup.sh`/`pull` self-bound at 15 min and
  stream local-write failures surface (`0c1ad07`, `OnceWriter`) — T11's
  unbounded-stream residual is now only `attach`/`logs`/`streamCmd` on the
  caller's ctx. Release-cache dir sync and `update` `.prev` are fail-closed,
  not best-effort (`bcd3297`; `docs/recovery.md` corrected to match — the
  earlier best-effort wording was the false mitigation this pass removes).
  `c6d7557` NUL-frames the git-config driver listing so a crafted value
  cannot forge a local driver line. `a556b27` single-lines intermediate
  error prints (`attach`/`ssh`/`list`/`drain`/`rollback`), not only `status`.
  Build gate: `af103ae` shellchecks workflow `run:` blocks; `3412293` pins
  `GOENV=off`/`GO111MODULE=on` and unexports `GOROOT`/`GOTMPDIR`; `45f2f33`
  fails `make release` without `VERSION` at parse time.
- **Dec 8 hardening synced (0.7.0–0.10.2).** Grok boot-environment tailcat
  (`72988aa`): `bootTailcat` (`internal/backend/grokenv.go`) puts the
  base64-encoded tailcat block into the repo's personal Grok environment
  as a boot terminal (`SetPersonalEnvironmentJson`, read back via
  `GetPersonalEnvironmentJson`, restored after the address lands or the
  launch fails), gated to a sole address-waiting launch for the repo
  (`soleLaunch`, `internal/cli/run.go`, `BootTailcat` in `Env`); the
  agent step stays the fallback and `flock` in `tailcatBlock`
  (`internal/backend/cloud.go`) serializes the two paths. The mtime probe
  in the orphan-release check is capability-split (`tc_mtime`: `stat -c %Y`,
  else BSD `stat -f %m`, else now — never releasing early on probe
  failure, `9c4e730`). Grok `Resume` (`72988aa`): `status`/`wait`/`attach`
  call `resumeAgent` (`internal/cli/cmds.go` `canResume`/`resumeAgent`),
  which sends `AddAsyncFollowupBackgroundComposer` with a fixed
  `holdFollowup` only when `Status` is provably `Finished` (one attempt,
  not in `rpcReadOnly`, `internal/backend/grok.go` `Resume`/`rpcAttempts`)
  — a finished agent's recycled VM strand is an availability fix, not a
  new principal. Cloud commit signing off (`03eb3ba`): `setup.sh` sets
  `commit.gpgsign`/`tag.gpgsign` false in the checkout, because Grok VMs
  sign with the provider's own key (GitHub shows those commits
  Unverified) — commits now go out unsigned, a provenance fact, not a
  trust gain (T7 note). `ls` installed-version refresh (`8cb0a0f`):
  for each `Running` session `refreshVersions` dials the machine
  (20 s `versionProbeTimeout`), runs `bin/gauntlet --version &&
  bin/microagent --version`, parses exactly two `name version` lines
  (`releaseTag`), and saves `v`-prefixed tags through the validated
  `Store.Save` path (`validate`'s `validVersion` gate,
  `internal/session/session.go`); a machine that does not answer or
  answers otherwise keeps the recorded versions — remote output crossing
  into local state only through that shape gate (T9/T11 refs in §2.2).
  Mistyped-flag refusals before launch (`8cb0a0f`, `bc5100a`): a leading
  `--rm`/`-status`-style dashed subcommand with no gauntlet flag is a
  usage error (`dashedCommand`, `internal/cli/cli.go` dispatch), and a
  flag within 2 edits of an `--rvm-` flag is refused naming the match
  (`nearRvmFlag`/`editDistance`) instead of launching a machine whose
  gauntlet rejects it after the dependency install — availability, no
  new boundary. Relative-key dial guard (`3a4adc5`): `KeyPathErr` is now
  enforced inside `fileKeySigner` and the `auth` file half
  (`internal/vm/vm.go`), so `attach`/`ssh`/`status` cannot read a
  cwd-relative (planted) key; `XDG_CACHE_HOME`/`agyLog` trim ASCII only
  like the other path envs (`internal/cli/cli.go` `cacheDir`,
  `internal/backend/agy.go` `agyLog`); an unreadable
  `MICROAGENT_CONFIG` fails `checkMicroagentConfig` up front
  (`internal/cli/run.go`); `update`/`upgrade` exempt from the relative
  `XDG_STATE_HOME` dispatch refusal (they read no session state).
  Release-cache permissions (`53ceb41`): `fetchRelease` creates the
  cache tree 0700 (`internal/github/github.go`), like the session store,
  since it holds binaries `update`/launch execute. Stranded-temp sweep
  (`a8bb637`): `textbound.PruneStaleTemps` (`internal/textbound/prune.go`,
  `StaleTempMaxAge` 1 h; `pull` passes `2*pullTimeout`) removes only
  plain regular files matching the publisher's own temp pattern past
  `maxAge`, called beside temp creation in `internal/github/github.go`
  `.download-*`, `internal/cli/update.go`, `internal/session/session.go`,
  grok trust/agy settings writers, `internal/cli/cmds.go` bundle temps,
  and `pruneLogTemps` (`internal/cli/cmds.go` `saveRunLog`) for per-ID log
  temps — SIGKILL-stranded bundles/logs no longer accumulate unbounded
  (T11). Platform null device (`9c4e730`): `safeGitConfig` pins name
  `os.DevNull` for `core.hooksPath`/`core.attributesFile`
  (`internal/gitrepo/gitrepo.go`) instead of a hardcoded `/dev/null`
  (relative on Windows); `scripts/sortie-git-safe.sh` (`53ceb41`) ships the
  same pins plus per-driver enumeration for the operator's own
  interactive git in a checkout. ntfy poll error kept (`9c4e730`): a
  deadline-only poll failure no longer overwrites the real last error
  (`internal/ntfy/ntfy.go` `WaitAddress`). `SECURITY.md` supported-version
  claim corrected in this pass: it named `## 0.2.0` as newest/latest
  tagged while `CHANGELOG.md`'s newest released section is `## 0.10.2`
  (below a live `## Unreleased`) and tags reach `v0.10.2` — the
  false-mitigation class §7 exists to remove; the
  relative-`SORTIE_SSH_KEY` dial guard above is now also stated there.
- **Session `Workdir` broad-path claims checked (`eabde34`).** Before
  this commit `validate` accepted any `/`- or `~/`-prefixed,
  `..`-free `Workdir`, and `setup.sh` `rm -rf`'d
  `"$WORKDIR"` unguarded before publishing a clone — a same-user
  crafted session file (T9) naming `/`, `~`, or a sibling session's
  checkout was a destructive-target class the model did not name.
  Both layers now refuse: exact client pin in `validate`
  (`grok` `/workspace`; `agy`/`ssh` `~/.sortie/<id>/<repo-name>`;
  `workdir_validate_test.go` rejects `/`, `~`, `/tmp`, `~/.ssh`,
  `~/work`, `/workspace/evil`, `~/.sortie/<id>`, nested-extra, and
  cross-backend shapes) and the `setup.sh` case guard
  (`/workspace` | `$HOME/.sortie/$ID/*`, else `refusing unsafe WORKDIR`).
  The remote guard is prefix-only (admits other/deeper paths under
  the own-session tree, and `/workspace` on any backend) — do not
  read it as the exact pin alone. `SECURITY.md` states the same.
- **`update` on Windows now refuses before the network (`43c96b0`).**
  `SECURITY.md` supported-versions previously implied `update` is the
  pickup path generally; on Windows it now refuses up front
  (`runtime.GOOS == "windows" && !*checkOnly` in `update`,
  `internal/cli/update.go`) before token lookup, the release-API
  call, and any download, with `update --check` still reporting the
  latest tag and `replaceFileAt`'s identical guard retained behind
  it. T1's same-origin checksum analysis is unchanged on supported
  platforms; the Python floor (`Makefile`/`CONTRIBUTING.md` 3.9→3.10)
  is corrected in the same commit and claimed nowhere in
  `SECURITY.md`.

## 8. Abuse cases

The operator is the only authenticated principal; there is no remote
attacker role with client credentials. The meaningful abusers are a
malicious repo, a deviating cloud agent, a compromised/fake machine, and
the operator's own flags.

- **A1 — Malicious repo on the VM.** `setup.sh` clones the operator's
  branch, and gauntlet/microagent then work in it as the SSH user, with
  `deploy_key` and `microagent.toml` in the parent session dir. Repo
  content (or prompt injection into the agents working on it) that reads
  `../deploy_key` or the config path gains push access to the repo and the
  config's contents; `build.zig.zon` can at minimum steer a toolchain
  download (T3, T10). Enabling path: `internal/remote/setup.sh`,
  `internal/remote/run.sh`, `internal/cli/run.go` `install`.
- **A2 — Fake or compromised machine.** A server reached via a spoofed
  tailcat address (T2, offered only the file-key signer), or a compromised
  ssh-backend server (offered file + agent keys, T8), receives the
  client's offered keys, sees every command typed into the fake tmux
  session, and answers probes (`exit-code`, logs, bundle) arbitrarily —
  including simply never creating the release file, holding the VM and
  its quota slot. Enabling paths: `internal/vm/vm.go` `dialTailcat`,
  `Interactive`; `internal/cli/cmds.go` `attach`, `wait`.
- **A3 — Deviating cloud agent.** The setup prompt is prose to an LLM
  (`internal/backend/cloud.go` `cloudPrompt`): a non-compliant agent can
  skip the checksum, run a different server, post a wrong address, read
  the checked-out repo, or keep its turn open past release. Detection is
  indirect (address wait timeout, status checks in `provisionCloud`).
  The one-shot `run.sh`/`setup.sh` guards (§6) stop an accidental replay
  from running gauntlet twice; they are same-user filesystem markers, so
  a deviating agent/workload can simply delete `running`/`exit-code` —
  idempotency guards, not a sandbox. Since `eaa886e`/`72988aa` the
  deviating-agent surface widens in two ways: the boot terminal
  runs `tailcatBlock` with no agent in the loop at all (a deviating
  *environment* write is now provider-persistent state, correctable
  only by the next launch's restore), and `Resume` will re-open a
  finished turn on a fixed script whenever local probes still see
  `running` so a hostile repo that keeps the run state lying can hold
  its VM/agent slot alive probe after probe (quota, A4).
- **A4 — Quota exhaustion by launches.** Nothing caps local sessions or
  parallel launches; each run consumes a grok (10) or agy (15) slot and a
  VM until release (`internal/backend/grok.go`, `agy.go` launch errors
  surface only the provider's refusal). `ls`/`wait` polling multiplies
  SSH dials per session (T11).
- **A5 — Operator self-harm via `--force`/`--all`.** `rm --force` on an
  unreachable SSH server forgets the session and deletes the GitHub deploy
  key but cannot wipe the machine, leaving config and checkout behind
  (T4); `rm --all` multiplies this. Cloud is no longer exempt from the
  evidence: since 11b973f an unreachable cloud `rm --force` writes the
  same fsynced `unreachable:` `.dropped` record before releasing
  (Release archives the agent but destroys the unchecked remote-only
  checkout), and a failed work check writes `unchecked:` on either
  kind — a failed evidence write fails closed even under `--force`.
  Guards: the unpushed-work refusal in
  `drain` applies only when the machine is reachable and `--force` is
  absent (`internal/cli/cmds.go` `removeOne`, `drain`, `writeDroppedWork`). Since `11b973f` the
  forget — ssh or cloud alike — first fsyncs an `ID.dropped`
  `unreachable:` record (fail-closed if that write fails), so the
  forgotten machine is at least named in evidence; the machine files
  themselves still remain.

## 9. Response readiness (notes only)

- **Audit trail.** There is no security audit log. Progress goes to stderr
  (`internal/cli/cli.go` `step`); the durable artifacts are session JSON,
  the remote `run.log` salvaged locally on `rm` (fsynced temp renamed
  over `ID.log`, capped at 256 MiB, `saveRunLog`) and the fsynced `ID.dropped` record a
  `--force` `rm` writes before destroying machine-only work — shas when the
  work check ran, `unreachable:`/`unchecked:` lines when it could not
  (`internal/cli/cmds.go` `drain`, `removeOne`, `writeDroppedWork`),
  and provider-side records. Deploy-key
  creation/deletion is inferable from session state and the warning paths
  in `internal/cli/run.go`, not from a dedicated log. Log structure is
  o11y-review's subject.
- **Disclosure path.** `SECURITY.md` exists and records scope, the
  absence of a published disclosure contact, and support as the latest
  tagged release only, rather than inventing a contact/process; maintainers still need
  to designate a contact.
- **Fix path.** The release mechanics a fix would ship through exist
  (tag → workflow build → GitHub release with checksums, consumed by
  `update`); no documented path from report to fix shipped exists in the
  repository beyond that.
- **Ownership/cadence.** No owner or review cadence for this model is
  named anywhere in the repo. Note only; revisit next pass should record
  once maintainers designate them.

## 10. Maintenance

Re-verify against code when any of these change: a new backend
(`internal/backend/` registry), a new outbound endpoint or env var, the
ntfy/tailcat address flow (topic entropy, conflict refusal), release/`update` mechanics (including SBOM/publish assets), the remote
script set (`internal/remote/`), remote-run and subprocess bounds
(`internal/vm/vm.go` `runCtx`/`boundedRunBytes`, `internal/textbound/`
`NewBoundedWriter`/`ReadSnippet`, `internal/cli/cmds.go` `maxBundleBytes`),
shared-state concurrency guards (`trustlock.go`, per-call unique temps,
`textbound.PruneStaleTemps`), grok personal-environment writes
(`grokenv.go` boot terminal / readback), agent-resume RPCs
(`Resume`/`resumeAgent`), `ls` machine-probed fields
(`refreshVersions`), and CLI flag-typo refusal (`dashedCommand`/
`nearRvmFlag`),
`rm` log salvage/dropped-work evidence (`saveRunLog`/`maxLogBytes`,
`writeDroppedWork`), build/media pinning + full-checksum coverage and
the race/nightly/cross gates (`Makefile`, `.github/workflows/ci.yml`),
release-tag cache confinement and checksums BOM handling
(`validReleaseTag`, `checksumFor`), snippet/display-vs-parse text
boundaries (`Snippet`/`TruncateBytes`/`LastLine`), corrupt-exit-code
refusal (`wait` file and `ssh` `ExitStatus`, both 0–255), backend↔transport
pairing + fail-closed `authFor` (`validTransportForBackend`, 56e93f3),
masked-error/overflow naming and parent-cancel visibility (95e7ad9),
atomic draft-first publish + Zig index validation + prompt `mktemp`
gating (87dd23a), prompt rerun convergence + shape-guarded stale-dir
removal (`cloudPrompt`, d523775/05f69a2), idempotent deploy-key DELETE
retry (`retrySafeDelete`), TOML quote/unquote (`tomlQuote`, 4d2281e),
repo-local git-config pinning (`safeGitConfig`, 12ba10b), local
subprocess process-group cancel (`internal/execctx`, 05f69a2),
corrupt-session isolation + cloud force-drop evidence (11b973f),
ambient build-env pinning (c99ccba), changelog content gate
(`check_changelog.py`, 262f795), provision/launch
rerun adoption (`provisionCloud`/`launchAt`), the `rm` ID gate
(`session.ValidID` in `remove`), the cache-dir platform fallback
(`LocalAppData` in `cacheDir`), `App` simulation seams (`Now`/`TopicReader`/`KeyReader`/
`Sleep`), Unicode/IDNA
identity handling (`internal/backend/ssh.go`, `internal/session/`),
corrupt-session `ls` isolation (`List` joined error), local git `safeGitConfig`
+ `execctx` process-group kill (agy `tmux` under `execctx` since `cabcfbb`), TOML quoting
(`tomlQuote`/`tomlUnquote`) + agy `UseNumber`, derived cloud pubkey
(`FileKeyPubAndErr`), `DeleteDeployKey` retry (`retrySafeDelete`),
ML-KEM key-exchange preference (`sshKeyExchanges`), `SingleLine`
terminal shaping, changelog non-empty gate (`check_changelog.py`) +
gate-failure propagation / ambient-env pinning (`Makefile` header),
`ls`/`doctor` output fields (`DisplayPath`, `list`), or CI/release
workflow pins (`.github/workflows/`, `.github/dependabot.yml`), journaled
hereby: unknown grok provider status + blind-release refusal
(`Status`/`Release`, `0561cd3`/`c162fff`), corrupt-store `no usable session`
(`Resolve`, `0561cd3`), local git driver pins + env stripping
(`driverOverrides`/`sanitizedGitEnv`, `ea53739`), text-boundary rune
tightening (`137f331`) + `status` run-state sanitization (`f755c13`),
deploy-key title sweep (`DeleteDeployKeysByTitle`, `f83e7b4`), torn trust
repair (`dropTornTrustSection`, `f83e7b4`), store-ancestor fsync
(`missingDirs`, `ab145e0`), subprocess `WaitDelay` (`28a0895`), portable
shell/`LocalAppData` fallbacks (`158adb6`), publish-job-scoped release
token (`22a5ec2`), and the `FuzzValidPubKey`/`FuzzRenderVarsQuoting`
harnesses (`4f73b85`), mixed-case git driver pins + ASCII-only folding
+ surrogate-rejecting TOML unquote + NFC/invalid-UTF-8 display redaction
(`23affbd`), driver-free git fast path (`driverFreeSubcommand`,
`f76f245`), swallowed close/writer surfacing + fsync helper
(`b9e0d56`; `SyncDir` home moved to `session` in `60df808`), shared
`LatestRelease`/`FetchRelease` fetch + 4096-line drain check
(`bd1be6b` client cap; remote `git log -n` bound `66fc06d`), SBOM
fail-on-unclassified-module (`30e5649`), durable `rm` logs dir +
update `.prev` rollback (`ensureLogDir`/`replaceFile`, `d42eb6d`),
negative deploy-key ID rejection (`validate`, `12fa619`), and
verified-upload release publish (`b281bc6`), prompt URL-part validation
+ repo API escaping + 4 MiB API cap (`validPromptBase`/`validPromptTopic`/
`repoEscaped`/`api`, `578cf5f`), dotted git driver pins
(`driverOverrides`, `eb2654b`), cloud orphan self-release + agy log-file
refusals (`ConnectedFile`/`orphanAfter`/`agyLog`, `e47d8bb`), relative
path env refusal (`StateDirErr`/`KeyPathErr`, `4e5c2a0`), update `.prev`
rerun-intact (`replaceFile`/`sameFileBytes`, `c2b02e7`), proxy-only fetch
+ SBOM union over release targets + `shellcheck --norc`/`go-fix` gate
(`Makefile` header, `scripts/make-sbom.py`, `8b4d4b6`/`8b16ccd`), pinned
govulncheck nightly (`make vuln`, `569f511`), saved fixed-region tailcat
key + restart loop (`cloudPrompt`, `7ab8fbd`), and exclusive `SaveNew`
session reservation (`start`, `9539e50` via `dc11f4d`), collapsed
download allowlist (`urlAllowed`/`safeParsedDownloadURL`, `50c6b91`),
BOM/grapheme/Unicode env-padding handling (`7f7baf5`), `--` terminator
in hand-parsed subcommands (`0a3ecbf`), invalid-UTF-8 display
replacement + branch validation (`af04235`), samePath gone-path
correction (`7e5e0cb`), torn grok trust-section repair (`f81ccf8`),
trust-lock/attach clock-sleep wiring (`1e9c3c5`), tested `TestCheck`
toplevel correction (`2ee4da7`), and dependabot workflow bumps
(`f8a110b`, `6519763`, `f5ab2dc`), pinned remote
fetches + SLSA provenance + fail-on-missing-license (`5d58867`,
`.github/workflows/release.yml` `provenance`, `Makefile` `release`),
persisted ntfy topic convergence (`provisionCloud`/`validTopic`,
`d6c89f7`), shipped-tag vuln scan + derived changelog gate
(`Makefile` `vuln`/`check`, `4bb6342`), dead-helper removal
(`textbound.IsHex`, `e98f2f9`), and Unicode-space unification
(`TrimEnvToken`/`hasVariationSelector`/`hasBadTermChars`, `6036f54`), foreign-session load refusal (`openSessionFile`, `930d643`/`fcb62ca`), ambient build-env pinning (`GOENV`/`GOROOT`, `3412293`), NUL-framed git-config listing (`c6d7557`), stalled-run bounds + `OnceWriter` (`pullTimeout`/`setupTimeout`, `0c1ad07`), durable `update` `.prev` (`replaceFile`, `bcd3297`), intermediate-print sanitization (`a556b27`), workflow-shell gate (`check_workflow_shell.py`, `af103ae`), relative `SSH_AUTH_SOCK` refusal (`AgentSockErr`, `c6fc993`), and `TERM`/branch alignment (`hasBadTermChars`/`ValidBranch`, `818048d`),
grok boot-terminal tailcat + finished-agent resume (`eaa886e`/`72988aa`,
`bootTailcat`/`Resume`/`Finished`/`soleLaunch`, `grokenv.go`), installed-version probes
in `ls` + dashed-subcommand refusal (`8cb0a0f`, `refreshVersions`/`releaseTag`/
`dashedCommand`), mistyped `--rvm-` refusal (`bc5100a`, `nearRvmFlag`),
`GIT_SSH_COMMAND` export + cloud `gpgsign` off (`82cfd99`/`03eb3ba`,
`internal/remote/run.sh`/`setup.sh`), restarted-tailcat address-line wait
(`4b343f3`), stale-temp sweeps + simulated-clock injection (`a8bb637`/
`c4833c0`, `PruneStaleTempsAt`), release-cache 0700 (`fetchRelease`) + `sortie-git-safe.sh`
(`53ceb41`), relative-key refusal in dial paths (`3a4adc5`, `KeyPathErr`
enforced in `fileKeySigner`/`auth`), cloud dependency-install step +
`--rvm-message` (`a714ec6`, `ValidateMessage`), and platform null device (`os.DevNull`, `9c4e730`), and — the Unreleased hardening after `3eb0fd9` synced in this pass — queued/paused grok states + once-only resume during the address wait (`Status`/`provisionCloud` `alive`, `fdf7554`), windows dir-sync (`syncDirHandle`, `14628d8`, new direct `golang.org/x/sys` require), capped-writer accepted-count + `StatusSnippet` dedup (`1f4f739`), agent-held resume during interactive `ssh` (`resumeWhile`, `9f4bd20`), grok-env/git-identity parser fuzzers (`57fbb3f`), permanent ntfy poll surfacing + any-5xx `Retry-After` (`b7c6c50`), trim/compare/measure units incl. `sameJSON` readback and ASCII-only `MICROAGENT_CONFIG` ( `18a2b9f`), help-spelling unification (`e75d35f`), redacted backend warnings (`2e68eba`), bounded `auth.json` decode + streamed config upload (`de8f94d`), and synced remote uploads/run markers (`6985702`) — and the hardening after `57fbb3f` synced in this pass: API token-redirect confinement (`apiClient`, `aa83770`), `=`-driver env-tier pins (`driverOverrides`, `c231860`), no-follow key/config reads + symlinked-update refusal (`OpenNoFollowRegular`/`readCappedKey`/`refuseSymlinkDst`, `ccdf1aa`/`cabcfbb`), missing-home fail-fast (`StateDirErr`/`microagentConfigErr`, `f9003a0`), exact-document normalized-decimal `sameJSON` (`samejson_number.go`, `f42c89d`), agy log cache refusal (`agyLog`, `f9003a0`), tmux under `execctx` (`cabcfbb`), pinned `GOMODCACHE` + full RELRO (`Makefile`, `d639af8`/`2a55e3b`), test-collection gate (`scripts/check_test_collection.py`, `c4a5e4d`), and supervised `pull` sync (`1017e1f`), poll redirect confinement + symlinked grok credential refusal (`pollClient`/`grokToken`, 2b03014), agy trust cap (`maxTrustedWorkspaces`, 28e01fc), status-enum + session-save seams (`Status.Valid`/`StatusErrOf`/`save`, 106d69a), first-save store-dir fsync + no-address force-rm evidence (27ccb2f), no-follow config check + backend naming (95eacca), shareable-error redactions (d8dcf18) — and the hardening after
`28e01fc` synced in this pass: parallel buffered gate batches +
monotonic timings (`ee4b0ef`/`4560b96`, `gate_run`/`gate_wait`,
`time.monotonic` in `Makefile`), workflow `timeout-minutes` gate +
pinned shellcheck fallback + fail-closed flag-drift check (`3507ab9`,
`_jobs_without_timeout`/`_assert_flags_match_makefile`), dead test
residue removal (`1d4f56c`), SBOM `go list` flags pinned to the
shipped set (`1803b83`, `compiled_modules`), fresh grok-env nonce
(`4560b96`, `grokEnvMark`), bounded deploy-key paging + pull fsync
skip + env-strip fast path (`cb8c2c3`, `listDeployKeys`/`synced`/
`asciiFoldEq`/`asciiFoldEqEnv`), help/doctor wording (`ab184eb`),
session-workdir exact pin + remote `WORKDIR` prefix guard
(`validate`/`setup.sh`, `eabde34`), Windows early self-update refusal
(`update`, `43c96b0`).
No threat ranking changed; no endpoint, boundary, or asset was added
or removed.
Handoff: T1–T12 are threats for
sec-review to confirm and fix; this document should then move fixed items
to §6 with their evidence.
