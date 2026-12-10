# Changelog

Notable changes to sortie, which follows [Semantic Versioning](https://semver.org/):
while 0.x, minor releases may break interfaces, and any change that
breaks a released interface is listed under "Breaking". Releases are
tagged `vX.Y.Z`; the tag, embedded version string and section here
match, and `.github/workflows/release.yml` refuses to publish a tag
with no section here.

## 0.14.0

### Added

- External provider backend (`--backend=provider`, `--provider=NAME` or `$SORTIE_PROVIDER`, repeatable `--provider-opt=KEY=VALUE`): delegates machine lifecycle (`provision`, `status`, `release`) over stdio JSON to a `sortie-provider-<NAME>` executable on `PATH` and connects over direct TCP SSH without `ntfy` or `tailcat`. Provider names are restricted to lowercase ASCII letters, digits and hyphens so session files cannot name arbitrary paths or flags; early `{"handle":...}` lines persist immediately for rollback on interrupt.
- Per-session pinned SSH host key (`host_key` on session records and `vm.Conn`): external providers can return an ephemeral machine's SSH host public key (`"<type> <base64>"`) for cryptographic verification on every dial without modifying `~/.ssh/known_hosts`.

### Fixed

- `rm --force` removes an `--image` session whose machine cannot reach Docker; plain `rm` refuses it with nothing removed, where both used to fail.
- `rm` signals the PID in `profile.pid` only while that process is still the profile, so after a reboot or a crashed launcher it cannot stop an unrelated process.
- `rm` and `prune` without a GitHub token name the deploy key (`"sortie ID"` on the repo) a launch interrupted before recording its ID may have left, instead of skipping the search silently.

## 0.13.0

First release under the sortie name. Releases through 0.12.0 used the previous name; `git show v0.12.0:CHANGELOG.md` has their notes.

### Breaking

- Renamed to Sortie: module `github.com/maci0/sortie`, binary and release assets `sortie_X.Y.Z_<os>_<arch>`, env vars `SORTIE_BACKEND` and `SORTIE_SSH_KEY`, local state under `sortie` (`XDG_STATE_HOME` or `~/.local/state`), remote work under `~/.sortie`, ntfy topics `sortie-<hex>`. The legacy updater cannot install Sortie: install sortie with `go install` or a release download, and finish or `rm` existing sessions with the old binary first, since Sortie uses a separate session store.
- Launching needs the `up` command; a bare `sortie` prints help. Flags use plain names (`--backend`, `--host`, `--message`, `--detach`, `--keep`), only arguments after `--` reach the profile, and an unknown flag or a bare argument before `--` is a usage error. The `upgrade` alias is gone; use `update`.
- Use `--profile=shell` to start a VM without running a workload. The remote log is `run.log` for every profile.
- `update --check` exits 3, not 1, when a newer release exists, so a script can tell it from a failed check. A failed `doctor` check also prints `sortie: a doctor check failed` on stderr.

### Added

- `-o json` (before the command) prints one JSON document from `up --detach`, `status`, `wait`, `pull`, `ls`, `rm`, `doctor`, `update` and `version`, and reports failures as a JSON error envelope on stderr. `sortie schema [COMMAND]` prints the [clispec](https://clispec.dev) 0.3 capability document.
- Launch profiles: `--profile` selects gauntlet (default), shell, k0s, nomad, bench, or geekbench; `--profile-file` runs your own script; `--env-file` uploads `NAME=VALUE` lines to the profile; `--image` runs the profile inside `docker run --privileged --network host`.
- A Grok launch that fails before its address arrives quotes the agent's last chat message in the error (one line, controls stripped, 300 bytes at most), so a refusal or a failed step shows without opening Grok.
- `doctor --backend=grok` warns about each live Grok agent sortie launched that no session tracks (running, finished, failed or paused, not archived), such as one whose session file was lost; `rm --force AGENT` archives one by its `bc-...` ID. The account's other Grok agents and rvm-gauntlet's are not listed.
- `prune` forgets archived or cancelled Grok sessions and deletes their deploy keys, keeping saved logs; it never contacts the machine.

### Changed

- `rm` refuses to release a cloud machine it cannot reach, or one with no recorded address, since it cannot check the run or the checkout for unpushed work; `rm --force` releases it anyway.
- `pull` drops `refs/remotes/sortie-<id>/*` refs for branches deleted on the machine.
- `doctor --profile=NAME` checks what `up` needs for that profile; the git, microagent, token and identity checks apply to gauntlet, and a missing repository is a failed check (was a warning).
- A `build.zig.zon` with a malformed `minimum_zig_version` fails setup instead of skipping the Zig install.
- `sortie-git-safe.sh` pins drivers from worktree-scoped config too, has no 64-pin limit, finds the subcommand after `--git-dir`, `-c` and similar options, and adds `--no-ext-diff` to `diff`, `log` and `show`.

### Fixed

- agy: `up` named the tmux session `=NAME`, so later commands could not find it.
- `rm` of a script profile stops the profile and its `--image` container before wiping the workdir.
- Grok: a non-sole launch strips a boot terminal an earlier session left in the environment, and `rm` archives a paused agent.
- A session file removed by a concurrent `rm` made `ls` warn of corruption and `rm --all` refuse.
- `ls` re-reads a session before recording its tool versions, so it no longer writes back a session a concurrent command changed or removed.
- Two `update` runs on one install directory take turns (Linux, macOS), so neither replaces the binary or its `.prev` rollback copy under the other.
- `--profile-file` and `--env-file` paths keep Unicode spaces and format characters at their ends; only ASCII whitespace is trimmed.
- Trust lock files are named `<id>.resume.lock` and `grok-env-<hash>.lock`, not `*.lock.lock`.
- A Resume, boot-terminal deploy or Grok environment restore holding a trust lock times out after 15s, before another process could treat the lock as stale (30s) and break it.
