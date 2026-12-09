# Changelog

All notable changes to sortie are documented here. This project
follows [Semantic Versioning](https://semver.org/); while it is still
0.x, breaking changes may land in minor releases, and any change that
breaks a released interface is called out under a "Breaking" heading
below. Releases are tagged `vX.Y.Z`, and the tag, the embedded version
string, and the section here are kept in sync: `.github/workflows/release.yml`
fails rather than publishing a tag with no section here.

## 0.13.0

First release under the sortie name. Releases up to 0.12.0 shipped as rvm-gauntlet; `git show v0.12.0:CHANGELOG.md` has their notes.

### Breaking

- Renamed from rvm-gauntlet to sortie: module `github.com/maci0/sortie`, binary and release assets `sortie_X.Y.Z_<os>_<arch>`, env vars `SORTIE_BACKEND` and `SORTIE_SSH_KEY`, local state under `sortie` (`XDG_STATE_HOME` or `~/.local/state`), remote work under `~/.sortie`, ntfy topics `sortie-<hex>`. `rvm-gauntlet update` cannot reach sortie releases: install sortie with `go install` or a release download, and finish or `rm` existing sessions with the old binary first, since sortie does not read rvm-gauntlet's state.
- Launching needs the `up` command; a bare `sortie` prints help. Flags lose the `--rvm-` prefix (`--backend`, `--host`, `--message`, `--detach`, `--keep`), only arguments after `--` reach the profile, and an unknown flag or a bare argument before `--` is a usage error. The `upgrade` alias is gone; use `update`.
- `--rvm-no-gauntlet` is replaced by `--profile=shell`. The remote log is `run.log` for every profile.
- `update --check` exits 3, not 1, when a newer release exists, so a script can tell it from a failed check. A failed `doctor` check also prints `sortie: a doctor check failed` on stderr.

### Added

- `-o json` (before the command) prints one JSON document from `up --detach`, `status`, `wait`, `pull`, `ls`, `rm`, `doctor`, `update` and `version`, and reports failures as a JSON error envelope on stderr. `sortie schema [COMMAND]` prints the [clispec](https://clispec.dev) 0.3 capability document.
- Launch profiles: `--profile` selects gauntlet (default), shell, k0s, nomad, or bench; `--profile-file` runs your own script; `--env-file` uploads `NAME=VALUE` lines to the profile; `--image` runs the profile inside `docker run --privileged --network host`.

