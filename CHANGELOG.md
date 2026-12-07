# Changelog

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
