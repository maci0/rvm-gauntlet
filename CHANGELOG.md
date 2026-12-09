# Changelog

All notable changes to sortie are documented here. This project
follows [Semantic Versioning](https://semver.org/); while it is still
0.x, breaking changes may land in minor releases, and any change that
breaks a released interface is called out under a "Breaking" heading
below. Releases are tagged `vX.Y.Z`, and the tag, the embedded version
string, and the section here are kept in sync: `.github/workflows/release.yml`
fails rather than publishing a tag with no section here.

## 0.13.0

### Breaking

- Renamed from rvm-gauntlet to sortie: module `github.com/maci0/sortie`, binary and release assets `sortie_X.Y.Z_<os>_<arch>`, env vars `SORTIE_BACKEND` and `SORTIE_SSH_KEY`, local state under `sortie` (`XDG_STATE_HOME` or `~/.local/state`), remote work under `~/.sortie`, ntfy topics `sortie-<hex>`. `rvm-gauntlet update` cannot reach sortie releases: install sortie with `go install` or a release download, and finish or `rm` existing sessions with the old binary first, since sortie does not read rvm-gauntlet's state.
- Launching needs the `up` command; a bare `sortie` prints help. Flags lose the `--rvm-` prefix (`--backend`, `--host`, `--message`, `--detach`, `--keep`), only arguments after `--` reach the profile, and an unknown flag or a bare argument before `--` is a usage error. The `upgrade` alias is gone; use `update`.
- `--rvm-no-gauntlet` is replaced by `--profile=shell`. The remote log is `run.log` for every profile.

### Added

- Launch profiles: `--profile` selects gauntlet (default), shell, k3s, k0s, nomad, or bench; `--profile-file` runs your own script; `--env-file` uploads `NAME=VALUE` lines to the profile; `--image` runs the profile inside `docker run --privileged --network host`.

## 0.12.0

- Adds --rvm-no-gauntlet for general-purpose SSH sessions. Fixes the GitHub release workflow so it can call the provenance generator.

## 0.11.0

### Breaking

- A `~/.grok/auth.json` larger than 1 MiB now fails to parse instead of loading: `grokToken` decodes through a 1 MiB limit so a runaway or corrupt file cannot be buffered whole on every RPC call. A well-formed login file is far smaller; if yours exceeds the cap, trim or regenerate it with `grok login`.
- A symlinked SSH private key (`RVM_SSH_KEY` or the default key), microagent config, or self-update target now refuses instead of being followed: key reads and the config upload open through `textbound.OpenNoFollowRegular`, and `update` refuses when the binary or its `.prev` rollback copy is a symlink. Replace the link with the real file (a symlinked directory component still works; only the final component is refused).
- `--help=x`, `--h=x`, `-help=x`, `-h=x`, `--version=x`, and `-version=x` as the first argument are now usage errors (exit 2, "takes no value") instead of being forwarded to gauntlet as launch flags; drop the `=value` (`--help`/`--version`). `doctor --rvm-message=...` is likewise now a usage error instead of silently ignored; drop it from `doctor` calls.

### Changed

- `make check` now proves every declared test runs: `scripts/check_test_collection.py` parses each `*_test.go` for Test/Fuzz/Benchmark/Example declarations, compiles each test binary for linux/darwin/windows (`go test -c`, never executed cross-GOOS) and reads the collected names with `go tool nm`, failing on any declaration no gated build collects instead of passing with it absent. `internal/version` (previously `[no test files]`, its parser covered only indirectly through cli/github fuzzers) gains direct Parse/Compare/CompareTags tests; the empty `internal/session/claim_chmod_test.go` residue and the never-called `killPID` test helpers are deleted, so no test binary pays compile or link cost for code that collects nothing.
- The Makefile now re-derives `GOMODCACHE` (blank it, `GOENV=off`, read `go env`) instead of honoring ambient environment: go trusts a pre-seeded module cache without re-hashing against `go.sum`, so an ambient `GOMODCACHE` pointing at tampered module source previously compiled unverified code into `make build` despite the proxy/sumdb pins (fresh downloads were verified the same whole time). A deliberate cache stays available as `make build GOMODCACHE=/path`.
- `doctor`'s `git user.name` / `git user.email` rows now answer from one `git config --get-regexp` call instead of two, and name a missing value (`git user.name is not set`) instead of echoing git's exit error; a failed call still fails both rows. The microagent config is now streamed to the machine through the upload byte budget instead of being buffered whole locally first, and a Grok launch whose personal environment already holds the same JSON no longer pays a redundant write-and-readback (`deployGrokEnv` skips it, so such a launch now issues no `SetPersonalEnvironmentJson` call at all). Backend provisioning warnings now redact home paths and flatten embedded newlines, so a warning line can be pasted whole and cannot forge a second log line.

### Fixed

- Concurrent Grok launches for one repo no longer strip each other's boot tailcat terminal: the boot-terminal deploy/restore is now serialized per repo and the restore removes only the terminal it deployed (re-reading the current environment inside the lock), instead of replaying a snapshot taken before a peer launch ran. A racing `setup.sh` clone publish likewise claims the workdir atomically (`mkdir`) and moves the clone's entries in, instead of `mv`-nesting its clone inside a winner's checkout (junk the winner's run could commit) or `rm -rf`-ing a fresh winner checkout in a check-then-act gap; a still-unpublished workdir with no `.git` remains the one retryable debris case.
- The Grok environment deploy nonce (`grokEnvMark`) no longer derives from the wall clock (`UnixNano`): a backward clock step or a replayed fixed simulator clock repeated the mark, and Grok drops a write whose text matches an earlier version, so the boot terminal silently never deployed. The mark is now a process counter plus random bytes, fresh on every call; `deployGrokEnv`/`deployOneGrokEnv` drop their unused clock parameter.
- Makefile gate timings (`test`, `race`, `check`, `cross`) now measure elapsed time on the monotonic clock (`python3 time.monotonic()`) instead of `date +%s` wall-clock deltas, which went negative or huge when NTP stepped the clock mid-gate.
- The Grok environment equality check (`sameJSON`) now requires exactly one JSON document per side and compares numbers in normalized decimal form instead of exact rationals: a document with trailing garbage or a second document no longer reads as unchanged, and a number with an absurd exponent (`1e100000000`) no longer reads as unequal to itself after seconds of `big.Rat` work — so a corrupt or hostile env document can neither skip a needed write nor wedge a launch. `FuzzSameJSON` and `FuzzLastLine` (provider-output last-line parser) join the fuzz suite.
- `pull`'s durability pass now syncs loose objects (its comment claimed them but only packs were walked) and every ancestor ref dir down to `refs/remotes/`, so a first pull's acked namespace cannot roll back whole on power loss while `rm` has already wiped the machine copy.
- First session save now fsyncs the store dir's own entry in its parent (the ancestor walk skipped the store dir itself): a power loss could roll an acked first session back to "no store dir at all" while the launch had already provisioned a machine and deploy key the vanished file named. `rm --force` on a cloud session whose agent launched but whose address never arrived now records the same durable `unreachable:` dropped-work evidence as an unreachable machine with an address, instead of archiving the agent with no record that the checkout and log were never inspected.
- Missing-home and relative-cache configuration no longer silently falls back to a temp-dir location that splits state from the operator's real files: with no home directory and no absolute `XDG_STATE_HOME`, store-backed commands refuse at startup (mirroring the cache-dir refusal) instead of listing a temp store as empty; a default SSH key or microagent config with no home refuses instead of anchoring under the temp dir, where a planted file passed `doctor` while a launch uploaded a different file; the agy log path now refuses a relative `XDG_CACHE_HOME` or missing home (error from `agyLog`) instead of routing status reads to a temp file that reports Unknown for a refused agent. A launch's `--rvm-help` and `--rvm-*` usage errors (exit 2) now win over the relative-`XDG_STATE_HOME` refusal, matching every other help/usage path.
- Unicode invisible-format handling completed at the identity and display boundaries: the remaining IDNA-droppable runes (Arabic number/head marks, shorthand/musical format, tag characters, Mongolian free variation selectors) are now refused by `textbound.HasControl` and dropped from display snippets, and refused in SSH user and host alike — previously a login carrying U+180B passed `parseHost` while its host spelling was refused, and peer error text kept the runes verbatim. `parseHost` now NFC-normalizes the whole `[user@]host` spec before splitting, so an NFD-spelled SSH login persists and dials as the NFC name the host half already used. The cloud prompt's loopback-http check now folds the hostname case-insensitively (ASCII-only), so `LOCALHOST` bases pass and a Kelvin-sign spelling cannot alias onto loopback.
- Local helper processes and HTTP connections no longer accumulate past their use: the tmux and `git config` helpers run through the process-group-cancel wrapper like every other local child (a timeout reaps their helpers instead of orphaning grandchildren holding the captured pipes), the shared HTTP clients bound their idle connection pools, successful response bodies drain their unread tail so the connection returns to the pool instead of closing, and the trust files (`~/.grok/trusted_folders.toml`, agy `settings.json`), SSH private key, and doctor's sibling `.pub` that were read whole on every launch/probe now read through a size cap (1 MiB keys/trust and settings files, 16 KiB `.pub`); an oversized trust/settings file now fails the launch naming the cap instead of being buffered whole.
- Remote uploads and run markers now sync before they are acked: `UploadCtx` fsyncs the staged file and the destination directory (the deploy key, microagent config, and the gauntlet/microagent binaries a launch installs), `run.sh` syncs the one-shot `running` claim, the `exit-code` record on both sides of its rename, and the cloud release touch, and the cloud wipe/`connected` touches sync likewise — a VM crash or power loss can no longer roll an acked install back to absent/short, resurrect a finished run for a duplicate relaunch, or lose the release signal after `rm` already deleted the session. `docs/recovery.md` now inventories the pulled-work salvage copy (`refs/remotes/rvm-ID/*` in the local repo, which rides the repo backup including `.git`) and states the logical-corruption recovery path (previous home-backup generation; no tool-kept PITR of the state dir).
- The ntfy address wait no longer polls a permanent status (400/401/403/404 from a custom server) until the full address timeout: it returns the coded poll error at once, like the GitHub and Grok clients. `Retry-After` is now honored on every transient status (429 or any 5xx), not only 429/503.
- Local `git` output parsing no longer keeps a trailing carriage return from a CRLF-terminated line ending: `GitCtx` removes a trailing CRLF (like the remote output reader) so a repo path, branch or remote parsed on a Windows-line-ending host does not gain a spurious `\r`.
- `make help` and bare `make` now work on a machine without Go (the bare invocation lists the targets via `.DEFAULT_GOAL := help` instead of silently building, and the help-only goal no longer errors on the `GOMODCACHE` derivation or leaks `go: not found` from the host probes) — previously `make help` failed with `cannot derive GOMODCACHE` despite the preflight promising it was the one go-less goal. `make check` and `make release` also preflight the declared python3 3.9+ floor upfront instead of failing mid-gate on a version-dependent script error.
- A git driver whose name contains `=` (`filter.a=b.clean`, selected by attributes as `filter=a=b`) is now pinned too: `GitCtx` and `scripts/rvm-git-safe.sh` ride the `GIT_CONFIG_COUNT` env tier for such names, since a `-c filter.a=b.clean=cat` argument splits at the first `=` and would set `filter.a` instead (`c231860`).
- `attach`/`ssh` reconnect notices and launch progress lines are serialized with the background agent-hold loop's warnings onto the one stderr sink (`writeErrLocked`): the reconnect notice previously wrote unlocked while `resumeWhile` wrote locked, racing a non-goroutine-safe sink (and interleaving the two notices) on reconnect.
- Documentation corrected to match the code: the make-check gate lists now include the Makefile-pins test; the architecture doc states that cloud backends clear the session topic after the address arrives and that rm also creates the release file; the repo-check comment and dirty-tree error no longer claim a cursor-branch push; the doctor probe comment notes jq/xz are Zig-only; and a stray line that had overwritten the Provenance heading is removed.
- Static-analysis gate tightened and de-duplicated: `go.mod` tidied (`golang.org/x/sys` is a direct windows-only require, not indirect, so `go mod tidy -diff` passes again); every `case` in `scripts/rvm-git-safe.sh` now carries an explicit `*)` arm and the script joins the single `add-default-case` shellcheck pass over all gate-owned shell files (plus `check-unassigned-uppercase` for it alone, since `run.sh`/`setup.sh` read rendered vars); the workflow-shell checker now asserts its flag list equals the Makefile's so local and CI cannot drift; `run.sh`'s sourced `~/.profile` directive carries its reason.
- `go.mod` tidy classification fix: `golang.org/x/sys v0.50.0` moves from indirect to direct so `go mod tidy -diff` passes on Go 1.27.4 (the gate failed at tidy before this change; same version, no dep added/removed). Shipped binaries now link with full RELRO: `LDFLAGS` gains `-bindnow`, so the PIE ELF carries `BIND_NOW`/`NOW` flags instead of partial RELRO with a lazy-bound GOT (the `GNU_RELRO` segment and non-executable `GNU_STACK` were already present). `scripts/makefile_pins_test.py` now asserts `BIND_NOW`/`NOW PIE` plus `GNU_RELRO`/`GNU_STACK` on Linux so the hardening cannot silently regress. README now states the SBOM is listed in `checksums.txt` (the release glob includes it), matching the Makefile.
- Interrupting `status`, `ls`, or `doctor` now exits 130 instead of 0/1: a cancelled probe no longer renders as plain `unknown`/FAIL and success, and `doctor` no longer folds a cancelled check into a failed check. Scripts keying on exit 0/1 for an interrupted probe must expect 130.
- Grok `QUEUED` agents now read as running and `PAUSED` as stopped instead of `unknown`, so `rm` can release a queued/paused agent instead of refusing it forever; a Grok agent that ends its turn before posting its address is now resumed once during the address wait instead of aborting the launch, and an interactive `ssh` shell resumes a finished agent while the shell runs. `status`/`ls` output for such sessions changes accordingly (`running`/`stopped` where it previously read `unknown`).
- Restored sessions are reachable again: when a state dir is restored from backup on a machine where the recorded repo path no longer exists, `Resolve` falls back to the newest session for the same GitHub repo (read from the current repo's origin) instead of reporting no session — only when every candidate's recorded dir is gone, never across repos.
- The GitHub API and Grok RPC clients now refuse cross-host and https-to-http redirects instead of following them with the token attached: a redirect off the initial host (or a downgrade) fails permanently. Same-host redirects still work.
- An overflowing `Retry-After` delta no longer wraps to a misleading wait: the parsed delay is capped instead of overflowing duration arithmetic.
- `update` on Windows now refuses before any network call or download instead of failing on a missing windows asset after contacting the release API; `update --check` still reports the latest tag there. The declared Python floor for `make check`/`make release` is corrected to 3.10 (`scripts/check_test_collection.py` uses unquoted `list[str]`/`dict[str]` annotations evaluated at definition time, which fail on 3.9 despite the documented 3.9 floor).

## 0.10.2

No changes to the binary since 0.10.1, whose release build failed on a timing-dependent test (`TestCloudPromptTailcatSurvives` read the restarted server's log before it printed its address); 0.10.1 was never published. This release ships the 0.10.1 changes.

## 0.10.1

### Fixed

- A mistyped `--rvm-` flag (`--revm-message`, `-rvm-detach`) went to gauntlet, which refused it only after the machine was up and the agent had spent up to 45 minutes installing dependencies. A flag within two edits of an `--rvm-` flag is now a usage error before anything starts, naming the flag it resembles; an unknown `--rvm-` flag names its nearest match too.

## 0.10.0

### Changed

- `ls` reads the gauntlet and microagent versions installed on each running machine and saves them, so a session updated in place (`bin/gauntlet update`, `bin/microagent update`) shows what it runs. A stopped machine shows the last versions read. A machine that does not answer within 20 s keeps the recorded ones.

### Fixed

- `rvm-gauntlet --rm ID` (and `--status`, `--attach` and the other subcommands gauntlet has no flag for) was taken as a gauntlet flag for a new launch. It is now a usage error naming the subcommand.
- The `ls|list`, `version|--version|-version` and `--rvm-help` lines of `--help` were out of line with the rest.

## 0.9.1

### Fixed

- Commits from a cloud run showed as Unverified on GitHub. The Grok VM's global git config signs every commit with the provider's own SSH key (`commit.gpgsign`, `gpg.format ssh`), which no key on the user's account can match. `setup.sh` now sets `commit.gpgsign` and `tag.gpgsign` to false in the checkout, so the run's commits go out unsigned.

## 0.9.0

### Added

- Grok VMs start tailcat at boot, before the agent acts. rvm-gauntlet adds the tailcat script as a terminal to the repo's personal Grok environment for the launch (`SetPersonalEnvironmentJson`, read back to confirm), adds a no-op `start` when the environment has none (Grok runs terminals only then), base64-encodes the command (Grok expands it once before running it), and restores the environment once the address is in or the launch fails. The agent's step 1 is the fallback, and an flock keeps the two from starting two servers. A launch skips this while another launch for the same repo still waits for its address.

## 0.8.0

No code changes since 0.7.0. Release cut after a repository cleanup that removed a stale remote-tracking ref and local scratch files.

## 0.7.0

### Added

- `status`, `wait` and `attach` resume a Grok agent that ended its turn while the run is still going: they send it a follow-up (`AddAsyncFollowupBackgroundComposer`) to go back to the hold loop, so Grok does not recycle the VM under the run. `attach` checks every two minutes; `status` shows `finished (agent resumed)`.

## 0.6.0

### Added

- `ls` shows the rvm-gauntlet, gauntlet and microagent versions a session was launched with. Sessions from earlier releases show `n/a`.
- A Grok agent that ended its turn (`BACKGROUND_COMPOSER_STATUS_FINISHED`) now shows as `finished`: its VM and run keep going until Grok recycles the VM. `rm` archives it; before, it read as `unknown` and `rm` refused to release it.

### Fixed

- The cloud prompt now tells the agent that ending its turn before step 3 prints RELEASE shuts the VM down, and to go straight from the install summary to step 3. A guild-rebrew agent ended its turn after writing the summary.

## 0.5.1

### Fixed

- `OnceWriter` now writes to the wrapped writer under its lock, as its "safe for concurrent use" contract says: SSH copies stdout and stderr from separate goroutines, and the race detector flagged the unguarded write. The v0.5.0 tag's release build failed on this and published nothing.

## 0.5.0

### Added

- Gate timing lines now mark failures: `test`, `race`, `sbom-lf`, `makefile-pins`, and each `cross` target print `(FAILED)` with their wall time, matching the other `make check` steps, so a kept log names the failed step without reconstructing it from exit status alone.
- Release provenance: `make release` builds verified in CI now publish SLSA provenance for every asset (binaries, `LICENSE`, `THIRD-PARTY-LICENSES.txt`, SBOM, `checksums.txt`) via `slsa-github-generator`, and a `sha256sum -c` check fails the release if `checksums.txt` does not verify against the built assets. `update` still verifies only the checksum file from the same release — it does not yet verify provenance, so a compromised release is not detected by either check.

### Fixed

- `agy` Release no longer deletes the agy log before the tmux session is confirmed gone: a failed release kept the session for retry but had already destroyed the refusal/failure evidence `Status` classifies from, degrading it to Unknown. The log is now removed only after a successful release. `docs/recovery.md` now inventories the agy log (`$XDG_CACHE_HOME/rvm-gauntlet/agy/`), the cloud-prompt tailcat state, and grok/agy trust files; corrects the deploy-key row (the private key exists only on the machine — no local original is kept); and states the post-restore and post-rollback `ls` verification steps.
- `update` now makes its `.prev` rollback copy durable before installing: the hard link is directory-fsynced before the rename, and a failed link aborts the update with the old binary intact instead of installing with no rollback copy. `pull` likewise fsyncs the received bundle before fetching it, so a power loss cannot ack the pull and lose machine-only work that a following `rm` then wipes. `docs/recovery.md` now states the restore chmod step for mode-widening backup copies.
- A relative `SSH_AUTH_SOCK` is now refused (absolute path only), like relative `RVM_SSH_KEY` previously: it was dialed against the launch cwd, so the same command from another directory could reach a different (or planted) agent socket. `doctor` FAILs its SSH-key line for the ssh backend; cloud backends ignore the variable. The `agy` backend's log cache likewise now uses the platform cache dir when `XDG_CACHE_HOME` is blank, instead of a hardcoded `~/.cache` that split it from every other cache file on macOS/Windows.
- A relative `RVM_SSH_KEY` is now also refused inside the SSH dial/probe key reads themselves (`attach`, `ssh`, `status`, doctor's server probe, not only launch `prepare`/`doctor`): previously those paths read the key cwd-relative, so the same session command from another directory could authenticate with a different (or planted) key. `XDG_CACHE_HOME` joins the other path envs (`XDG_STATE_HOME`, `RVM_SSH_KEY`, …) in trimming only ASCII whitespace — a leading Unicode space stays part of the path instead of being token-trimmed away in both `cacheDir` and the `agy` log cache — and an unreadable `MICROAGENT_CONFIG` file now fails launch preparation and `doctor` at once instead of only at install time, after a machine was provisioned. `update`/`upgrade` no longer refuse on a relative `XDG_STATE_HOME` (they read no session state; their cache-dir check still applies).

- Portability probes no longer assume a GNU userland: the cloud prompt's orphan-release check reads the tailcat log mtime through a capability split (`stat -c %Y`, else BSD `stat -f %m`, else now — never releasing early on probe failure) instead of GNU-only `stat -c`, which broke the arithmetic on BSD/macOS/BusyBox `stat`; and the local git safety pins name the platform null device (`os.DevNull`) for `core.hooksPath`/`core.attributesFile` instead of a hardcoded `/dev/null`, a relative path on Windows.
- The edit loop no longer reports a pass that ran nothing: `make test-one` with a `RUN` pattern matching no test now fails (it printed `PASS`/`[no tests to run]` and exited 0, so a renamed or mistyped test name looked green). The `make check` gofmt step likewise now fails on a gofmt error (exit status, not just unformatted-file output), so a syntax error in a build-tagged file the plain `go vet` cannot see (e.g. `internal/tools`, `//go:build tools`) fails at the gofmt step instead of passing silently there.
- A cloud launch retried after a crash between agent launch and address arrival no longer mints a second ntfy topic (which no agent posts to, so the address wait timed out) or a second agent. The topic is persisted in the session file (`topic`, additive with `omitempty`) before launch, reused on the rerun, and cleared once the address lands. Sessions written by 0.2.0 still load unchanged; a 0.2.0 binary rejects a file carrying `topic` as corrupt (`DisallowUnknownFields`), so finish or `rm` such a session before downgrading.
- A rerun of the cloud prompt's step 1 against a live tailcat server no longer re-posts the same address to the ntfy topic: a `posted` marker in the tailcat dir records the delivered address, and the rerun skips the duplicate notification (a post that never succeeded writes no marker, so the next run retries it).
- Session IDs naming impossible calendar dates (Feb 29 in a non-leap year, Feb 30, month 13, hour 24) are now rejected as corrupt instead of loading as launch instants (`ValidID` delegates the range check to `time.Parse`; the legacy year-less form keeps Feb 29). No ID `NewID` produces is affected. The ntfy address wait likewise no longer sleeps a server-controlled `Retry-After` past its own timeout, and the trust lock's no-identity stale fallback no longer reads elapsed time off the lock file's mtime, which a forward clock step could age under a live holder.

### Changed

- `rm`'s unpushed-work check now accepts uppercase hex SHAs from the machine listing (shared `textbound.IsHex`); lowercase-only before. Session `base` validation likewise accepts mixed case within the existing 7–64 length bound — no previously loadable file becomes unloadable.
- `SyncDir` moved from `session` back to `textbound` (its home before `60df808`), joining `HomeDir`/`RedactFSErr` as the shared low-layer fsync/path helper: `github` no longer imports `session` just to sync its release-cache directory. No behavior change.
- The control/invisible-format refusal for shell-bound fields now lives once as `textbound.HasControl`, shared by session validation, the git-branch gate and `vm`'s TERM check; the TERM check now also refuses format runes (e.g. a zero-width space inside `TERM`) instead of passing them to the pty request.

## 0.4.0

### Added

- Grok agents are renamed to `gauntlet OWNER/REPO@BRANCH (ID)` once their VM reports its address, instead of the title Grok generates from the prompt ("Tailcat ssh server"). A failed rename is a warning.

### Fixed

- Pushes from a run never worked with a deploy key: gauntlet sets `GIT_SSH_COMMAND=ssh` unless it is already set, which overrides the checkout's `core.sshCommand`, so git looked up the `rvm-github` alias as a real hostname ("Could not resolve hostname rvm-github"). `run.sh` now exports the checkout's `core.sshCommand` as `GIT_SSH_COMMAND` before starting gauntlet.
- gauntlet runs under `C.UTF-8` unless a UTF-8 locale is already set, and `attach` runs `tmux -u`: the SSH session has no locale, so the dashboard drew every non-ASCII character as `_`.

## 0.3.0

### Added

- Cloud agents now install what the repository needs to build and test (system packages, pinned toolchains, dependencies) after posting their address, and write a summary to `~/.rvm-ready`. On a cloud VM, `run.sh` waits for that file (up to 45 minutes), shows the summary, and sources `~/.profile` before starting gauntlet; without the file it starts gauntlet anyway.
- `--rvm-message=TEXT` adds your own instructions to a cloud agent's prompt, carried out after the dependency install and before gauntlet starts. Up to 4000 bytes of UTF-8 without control characters other than newline and tab; refused with the ssh backend.

## 0.2.1

### Fixed

- `attach` and an interactive `ssh` shell no longer panic with "close of closed channel" when the connection drops. The keepalive's lost-connection path closed the VM's done channel outside the `sync.Once` that `Close` uses, so the `Close` that followed closed it again.

## 0.2.0

### Breaking

- Session IDs are now `YYYYMMDD-HHMMSS` in UTC (`NewID` in `internal/session/session.go`); the 0.1.1 format was `MMDD-HHMMSS` in local time. Old session files still load, and existing sessions keep being addressed by the ID they were created with — but scripts matching an ID by pattern, and remote dirs `~/.rvm/ID/` and tmux names `rvm-ID` derived from one, see the new form for sessions started after this change.
- A relative `XDG_STATE_HOME` is now an error for store-backed commands (`doctor` FAILs its session-state line) instead of being silently ignored in favour of `~/.local/state/rvm-gauntlet/`; set an absolute path or unset it. Relative `RVM_SSH_KEY`/`MICROAGENT_CONFIG` values are likewise refused (absolute only). 0.1.1 resolved a relative `XDG_STATE_HOME` against the working directory. Move anything already stored under a relative path, or set an absolute `XDG_STATE_HOME`.
- Session files are now validated strictly: unknown keys, a file-name/id mismatch, an unknown `backend` or `transport`, and any other present-but-malformed field (`base`, `repo`, `dir`, `workdir`, `addr`, control characters) are reported as corrupt instead of being silently acted on. Files written by released versions contain none of these and still load unchanged; hand-edited or future-version files may now be refused.
- Environment values for `RVM_BACKEND`, `GH_TOKEN`/`GITHUB_TOKEN`, `MICROAGENT_CONFIG`, `RVM_SSH_KEY`, `XDG_STATE_HOME` and `SSH_AUTH_SOCK` are trimmed of surrounding ASCII whitespace, and a blank (or whitespace-only) `--rvm-backend=`/`--rvm-host=` value is now an error instead of silently falling back to the default; `RVM_BACKEND=` set to blank still means the default backend. `doctor` also now fails its SSH-key check when the key file exists but is unparseable (or passphrase-protected) and no ssh-agent answers, where it previously only checked that the file exists.
- Usage errors — a bad flag or argument, before anything ran — now exit with status 2 instead of 1, and extra arguments are rejected instead of being silently ignored (`ls`/`version`/`update` with any argument, `attach`/`logs`/`status`/`pull`/`wait`/`rm` with more than one ID, an unknown `help` topic). `wait`/`rm`/`update` flag-parse errors print usage once to stderr instead of twice. Scripts testing `$? = 1` for these cases must switch to 2; a valid `wait` still mirrors gauntlet's exit status.
- A launch without `--rvm-detach`, `attach`, and an interactive `ssh` shell now refuse to run without a terminal instead of failing obscurely inside the remote tmux/SSH session; start detached with `--rvm-detach` and follow with `wait` or `logs`.
- `ls` output changed: the `ARGS` column is gone (gauntlet flags may carry paths or personal data; the full args stay in the session file), and an empty `ls` prints `no sessions` on stdout instead of stderr. Scripts parsing the old columns, or reading `no sessions` from stderr, must adjust.
- `ssh ID COMMAND` now exits with the remote command's status instead of 1 for every failure (output already shown, no extra message); an interactive `ssh` shell still needs a terminal. Scripts testing `$? = 1` for a failing remote command must read the command's own code.
- Interrupted `logs` now exits 130 instead of 0 (Ctrl-C/SIGTERM), matching every other command; scripts that treated a clean `logs` exit on Ctrl-C as benign must expect 130. `doctor --rvm-detach`/`--rvm-keep` are now usage errors (exit 2) instead of being silently ignored — `doctor` starts nothing, so drop those flags from `doctor` calls.

### Added

- Release assets now include `LICENSE` and `THIRD-PARTY-LICENSES.txt`, generated from the modules compiled into the binary, alongside `checksums.txt`. The CycloneDX SBOM (`rvm-gauntlet_X.Y.Z.cdx.json`, from `go list -deps` + `go.sum`) ships as a release asset too and is covered by `checksums.txt`.

### Fixed

- A cloud VM whose tailcat server died stayed unreachable for the rest of the run: the server used an ephemeral key, so any restart got a new address. The prompt now saves a key with `tailcat genkey --fixed-region` and runs `tailcat serve --key=...` under a loop that restarts it, so a crashed server answers again on the recorded address. A rerun of step 1 after the loop itself died stops the orphaned server's process group first. Sessions started before this change still use an ephemeral key.
- `attach` prints `==> connecting to ID` before dialing; a dial to an unreachable machine retries for several minutes and used to show a blank terminal.
- The release publish step no longer exposes a half-updated release: title/notes are written only after the assets are uploaded and the uploaded set is read back unchanged, an already-published release is hidden back to a draft before `upload --clobber` replaces its assets in place (a mid-upload failure previously left `update` reading new notes over clobbered/missing assets), and the upload lists the eight expected assets explicitly instead of globbing the directory — the glob also matched the SBOM and uploaded it twice, and would have shipped any stray file in `dist/`. A failed upload now leaves an invisible draft that a rerun completes.
- `rm`'s log-dir parent sync now calls `session.SyncDir` like every other caller (the move to session left one `textbound.SyncDir` call behind, which no longer compiled), and a simulated run's fixed clock now reaches the grok RPC Retry-After/trust paths (`SetRPCNow` at dispatch, beside `SetRPCSleep`) instead of only the launch path.
- `make check` now also fails on pending `go fix` modernizations (`go fix -diff`, previously never gated, so 23 autofixable rewrites accumulated in 17 files), compiles every `scripts/*.py` script (a syntax break in the release-only SBOM script previously surfaced only after the tag push), and runs shellcheck with `--norc` so a stray `.shellcheckrc` cannot silently disable gate checks; `make cross` runs the same fix-diff per GOOS.
- Gate time no longer pays for the same suite twice on every push: `make check` drops its second full pass under the race detector (measured ~6s plain vs ~14s race on this host), and the nightly scheduled race job and `make release` run it instead, so a race still fails the schedule and the release. `make check` now prints a measured wall-clock total, and its skips summary lists `--- SKIP` lines separately from `[no test files]` packages instead of conflating them. `make cross` no longer fails its windows vet leg on `syscall.Kill` in a unix-only test helper (split behind `killPID` unix/windows test files).
- Cloud launches now derive the SSH public key from the private key instead of reading the sibling `.pub`: a missing, stale or mismatched `.pub` previously passed launch validation and provisioned a VM that authorized a key the client never offered (auth failure only after agent launch and VM boot). `doctor` warns when a sibling `.pub` disagrees with the derived half. Help and README now also list `SSH_AUTH_SOCK`, `LocalAppData` (Windows cache fallback) and `TERM`, and state that cloud backends require an unencrypted file key.
- `ls` ages can no longer go hugely negative when the clock steps back between runs.
- `update` no longer downgrades a build that is ahead of the latest release (it previously only compared for equality), and `update` replaces the binary durably (fsynced file, then directory, after the rename), keeping the replaced binary beside it as `<binary>.prev` so a bad release rolls back locally without a re-download. The `logs/` dir under the state dir is now created with its parent fsynced too, so a salvaged run log or `--force` dropped-work record cannot roll back on power loss after `rm` has wiped the machine copy.
- Release downloads are host-checked per asset and streams are capped (512 MiB binaries, 16 MiB checksum file), with the stored checksum verified before a cached binary is reused. A malformed checksum file or a release with no matching asset is now an error instead of a silent hash mismatch.
- `rm` now fails closed: a failed log save or worktree check aborts before anything is wiped unless `--force` is given, and `--force` records the dropped commits durably (fsynced `logs/ID.dropped` in the state dir) before wiping. Rerunning `rm` after a partial wipe converges instead of truncating the saved log or failing on the missing checkout. An unreachable cloud session forgotten with `--force` leaves the same `ID.dropped` record (an `unreachable:` line naming no shas) instead of none.
- Re-running launch setup on the machine (`setup.sh`, and `run.sh` under it) converges instead of starting gauntlet twice, so a retry after an ambiguous failure no longer duplicates commits, pushes and review passes. Setup also now refuses a non-`linux/amd64` remote loudly (gauntlet/microagent assets are linux/amd64) and accepts `shasum -a 256` where GNU `sha256sum` is absent.
- Repeated execution now converges where a crash or retry could duplicate or strand work: `rm`/rollback sweep a session's deploy keys by its `rvm-gauntlet <id>` title as well as by recorded ID, so a key created on GitHub whose ID never reached the session file (killed between the create and its save) is deleted instead of leaked, and a rerun finds none left (`DeleteDeployKeysByTitle` in `internal/github/github.go`); `setup.sh` clones into a per-process temp and renames it into place, so a racing rerun no longer fails cloning onto the winner's checkout (which rollback then wiped); `run.sh` records its exit code via temp+rename, so a kill mid-write cannot leave a torn status `wait` misparses; and a torn grok trust append (crash mid-write) is repaired on the next launch instead of accreting invalid TOML forever.
- Concurrent launches in the same second can no longer clobber each other's session file (atomic claim), and a cloud agent is persisted before the address wait, so a kill there cannot orphan the VM.
- Subcommand help (`attach --help`, `doctor --help`, `help <command>`, `wait`/`rm`/`update -h`) now prints help and exits 0 instead of resolving a session or starting a launch.
- `doctor` now also checks `user.name`/`user.email` (after the repo check passes) and accepts either SHA-256 tool on the ssh server, so a macOS server with only `shasum` is no longer falsely refused.
- Configuration is validated fail-fast at launch instead of failing late or misleadingly: an unknown backend name (`RVM_BACKEND`/`--rvm-backend` typo) is now named before the terminal check instead of being masked by "attaching needs a terminal"; `MICROAGENT_CONFIG` must name a regular file (a directory previously passed `doctor` and `prepare`, failing only at install after a machine was provisioned); `doctor` now also reports the release cache dir, so a relative `XDG_CACHE_HOME` FAILs there instead of failing every later launch and `update`; and `TERM` is trimmed of surrounding ASCII whitespace like every other env value, so a padded `TERM` no longer requests a pty type no terminfo names.
- `rm` deploy-key cleanup now matches a 404 by status code instead of by the rendered error text, so a non-404 whose body mentions "404 Not Found" no longer reads as deleted, and a 404 worded differently still does. GitHub calls also send the pinned `X-GitHub-Api-Version` header and a JSON `Content-Type` on requests with a body, and a release response without `tag_name` is now an error instead of deriving asset names from an empty tag. Only the binary and checksum assets a fetch actually downloads are host-checked; an unrelated asset on another host no longer fails the fetch.
- Grok status/release calls now apply one retry rule: the read-only status call retries transient failures, the mutating archive call gets a single attempt.
- Portability on the claimed platforms (Linux/macOS local, Linux x86_64 remote): session resolution now matches through symlinked prefixes and case-only spellings on case-insensitive filesystems; DisplayPath collapses $HOME via the platform separator; a missing home no longer yields cwd-relative key/config/state paths; setup.sh drops GNU --quiet from its BSD shasum fallback and runs its rerun guard before tool probes; the release SBOM uses LF endings on every platform and make release names python3 when missing.
- Reproducible, hermetic release builds: release binaries are built as PIE (`-buildmode=pie`); `checksums.txt` now covers every release asset (`LICENSE`, `THIRD-PARTY-LICENSES.txt`, the SBOM, and the binaries) instead of only the binaries; a failed `go list` while generating `THIRD-PARTY-LICENSES.txt` now fails the release instead of shipping an empty license list; module fetching is pinned to `proxy.golang.org` + `sum.golang.org` with no `GOPRIVATE` bypass (`-mod=readonly` was already enforced); `make check` also runs the SBOM LF test, and CI's cross job runs the same `make cross` target developers run locally.
- The build now also ignores ambient `GOAMD64`/`GOARM64`, `GODEBUG`, `GOFIPS140` and `GOWORK` (environment or `go env -w`), so a machine-level `GOAMD64=v3`, a `GODEBUG` override, a FIPS crypto backend, or a stray `go.work` (local or in a parent directory, with `use`/`replace` directives the committed `go.mod` never had) can no longer silently change the binary `make build`/`make release` produces; `SOURCE_DATE_EPOCH` is honored when supplied and otherwise pinned to `0`. README's `go install` example now pins an exact `vX.Y.Z` instead of floating `@latest`.
- `--rvm-host` now rejects empty DNS labels (`a..b`, `.box`) at launch instead of persisting a session that session validation would refuse to load back.
- One corrupt session file no longer blocks the rest: `ls` warns (naming the file) and lists the good sessions, and ID-less resolution reaches a good session instead of failing; only `rm --all` still refuses until the corrupt file is fixed or deleted. Explicitly naming the corrupt ID still fails.
- SSH key-file and known_hosts errors now collapse `$HOME` to `~/` like other shareable errors, instead of leaking the raw home path (doctor output). Backend, CLI and git errors likewise no longer echo argv or home paths.
- Build outputs no longer tracked in git: a 32 MB Windows binary and a Python `__pycache__` file were committed by accident and are now removed and covered by `.gitignore` (`*.exe`, `__pycache__/`, `*.pyc`, plus the release-notes scratch file `dist-notes.md`); the release workflow's `contents: write` token is now scoped to the publish job instead of the whole workflow, so build and tag-check steps run read-only.

## 0.1.4

### Fixed

- Two launches in the same second got the same session ID and shared a state file; IDs are now reserved with an exclusive create.

### Changed

- The cloud prompt states plainly whose workspace it is, what the SSH server is for, and that it accepts only the owner's key. Verified on Grok. Antigravity's agent still declines, and an agy timeout now says so.

## 0.1.3

### Fixed

- A cloud agent whose VM was never reached (address lost, launch rolled back) ended its turn never, holding a provider slot; it now ends it 20 minutes after start unless rvm-gauntlet connected. Closing the local agy CLI does not end a remote turn.
- agy refusals are read from the CLI's own log (`--log-file`): the TUI redrew over the error, so a refused launch waited 10 minutes.

### Reverted

- 0.1.2's one-line agy prompt: the launches it addressed had been refused at the environment limit, not confused by the prompt.

## 0.1.2

### Changed

- The cloud prompt carries the public key without its comment, so the provider no longer sees the local user and host name.
- agy gets the prompt on one line; a multi-line prompt showed only its first line and got no reply (untested fix: the account was at its environment limit).

## 0.1.1

### Fixed

- A command without an ID acted on the newest session of any repo; it now picks only the current repo's sessions, or the sole session outside a repo.
- A `--` before the gauntlet flags was forwarded, and gauntlet rejected every flag after it.
- An agy launch refused by the 15-environment limit waited 10 minutes instead of failing at once.

### Added

- `pull` also fetches uncommitted work, untracked files included, as `rvm-ID/wip`; `rm` counts pulled work as saved.

## 0.1.0

### Added

- Backends `grok`, `agy` and `ssh`, chosen with `--rvm-backend` or `RVM_BACKEND`.
- Commands `attach`, `logs`, `ssh`, `status`, `wait`, `pull`, `ls`, `rm`, `doctor`, `update`, `version`.
- Failed or interrupted launches roll back: agent stopped, deploy key deleted, session forgotten.
- `rm` saves the run log and refuses to drop commits that are only on the machine unless `--force`.
