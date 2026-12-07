# Changelog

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
