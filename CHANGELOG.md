# Changelog

All notable changes to rvm-gauntlet are documented here. This project
follows [Semantic Versioning](https://semver.org/); while it is still
0.x, breaking changes may land in minor releases, and any change that
breaks a released interface is called out under a "Breaking" heading
below. Releases are tagged `vX.Y.Z`, and the tag, the embedded version
string, and the section here are kept in sync: `.github/workflows/release.yml`
fails rather than publishing a tag with no section here.

## Unreleased

### Breaking

- Session IDs are now `YYYYMMDD-HHMMSS` in UTC (`NewID` in `internal/session/session.go`); the 0.1.1 format was `MMDD-HHMMSS` in local time. Old session files still load, and existing sessions keep being addressed by the ID they were created with — but scripts matching an ID by pattern, and remote dirs `~/.rvm/ID/` and tmux names `rvm-ID` derived from one, see the new form for sessions started after this change.
- A relative `XDG_STATE_HOME` is now ignored (per the XDG spec) and sessions fall back to `~/.local/state/rvm-gauntlet/`; 0.1.1 resolved a relative value against the working directory. Move anything already stored under a relative path, or set an absolute `XDG_STATE_HOME`.
- Session files are now validated strictly: unknown keys, a file-name/id mismatch, an unknown `backend` or `transport`, and any other present-but-malformed field (`base`, `repo`, `dir`, `workdir`, `addr`, control characters) are reported as corrupt instead of being silently acted on. Files written by released versions contain none of these and still load unchanged; hand-edited or future-version files may now be refused.
- Environment values are trimmed of surrounding whitespace, and a blank `--rvm-backend=`/`--rvm-host=` value is now an error instead of silently falling back to the default. `doctor` also now fails its SSH-key check when the key file is unparseable or no ssh-agent answers, where it previously only checked that the file exists.

### Added

- Release assets now include `LICENSE` and `THIRD-PARTY-LICENSES.txt`, generated from the modules compiled into the binary, alongside `checksums.txt`.

### Fixed

- `ls` ages can no longer go hugely negative when the clock steps back between runs.
- `rm` deploy-key cleanup now matches a 404 by status code instead of by the rendered error text, so a non-404 whose body mentions "404 Not Found" no longer reads as deleted, and a 404 worded differently still does. GitHub calls also send the pinned `X-GitHub-Api-Version` header and a JSON `Content-Type` on requests with a body, and a release response without `tag_name` is now an error instead of deriving asset names from an empty tag. Only the binary and checksum assets a fetch actually downloads are host-checked; an unrelated asset on another host no longer fails the fetch.
- Grok status/release calls now apply one retry rule: the read-only status call retries transient failures, the mutating archive call gets a single attempt.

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
