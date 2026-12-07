# rvm-gauntlet

Go CLI that runs gauntlet on a remote machine. Layout and design: [docs/architecture.md](docs/architecture.md). Provenance ledger: [docs/provenance.md](docs/provenance.md). Contributing (setup, single-test loop, PR gate): [CONTRIBUTING.md](CONTRIBUTING.md).

## Gates

- `make check`: gofmt, go vet, shellcheck on `internal/remote/*.sh`, and `go test ./...` with `TMPDIR` under `.scratch/`.
- A change to `internal/remote/*.sh` needs a rebuild: the scripts are embedded.

## Rules

- A new flag or command lands in `usage` (`internal/cli/cli.go`) and the README in the same change.
- Secrets (microagent config, deploy keys) go only over SSH, never into an agent prompt, argv, or a log line.
- Remote commands run in the user's login shell (bash or zsh); quote what zsh expands.
- Releases: tag `vX.Y.Z` on main with a CHANGELOG section; `.github/workflows/release.yml` builds and publishes `rvm-gauntlet_X.Y.Z_<os>_<arch>` and `checksums.txt`, the asset names `update` expects.
