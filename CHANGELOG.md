# Changelog

## 0.1.0

### Added

- Backends `grok`, `agy` and `ssh`, chosen with `--rvm-backend` or `RVM_BACKEND`.
- Commands `attach`, `logs`, `ssh`, `status`, `wait`, `pull`, `ls`, `rm`, `doctor`, `update`, `version`.
- Failed or interrupted launches roll back: agent stopped, deploy key deleted, session forgotten.
- `rm` saves the run log and refuses to drop commits that are only on the machine unless `--force`.
