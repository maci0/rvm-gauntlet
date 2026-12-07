# rvm-gauntlet

Go CLI that runs gauntlet on a remote machine. Layout and design: [docs/architecture.md](docs/architecture.md). Provenance ledger: [docs/provenance.md](docs/provenance.md). Contributing (setup, single-test loop, PR gate): [CONTRIBUTING.md](CONTRIBUTING.md). `CLAUDE.md` is a symlink to this file; edit `AGENTS.md` only.

## Gates

- `make check`: gofmt, go vet, shellcheck on `internal/remote/*.sh`, and `go test ./...` with `TMPDIR` outside the tree (see `TEST_TMP` in the Makefile; requires `shellcheck` on PATH, the target names it if missing).
- Single test: `make test-one PKG=./internal/ntfy RUN=TestWaitAddress`.
- A change to `internal/remote/*.sh` needs a rebuild: the scripts are embedded (`//go:embed` in `internal/remote/remote.go`); `make check`/`make build` rebuilds, a plain `go test` also re-embeds.

## Rules

- Never weaken `make check` to pass it; fix the code that fails it.
- A new flag or command lands in its help in the same change: top-level flags and the command list in `usage` (`internal/cli/cli.go`); `wait`/`rm`/`update` flags in their `fs.Usage` (`internal/cli/cmds.go`, `internal/cli/update.go`); and the README usage block. The per-command `fs.Usage` strings are the only help for those flags — `usage` does not repeat them.
- Secrets (microagent config, deploy keys): upload only over SSH; never put them in a cloud-agent prompt, argv, or a log line. The GitHub token and SSH private key never leave the local machine.
- Remote commands run in the user's login shell (bash or zsh); quote values zsh expands (e.g. a leading `=`) with `remote.Quote`/`remote.Path` (`internal/remote/remote.go`), e.g. `tmuxTarget` in `internal/cli/cli.go`.
- Releases: push a `## X.Y.Z` CHANGELOG section to main first, then tag `vX.Y.Z` (exact semver, no suffix; the tag is stripped to `X.Y.Z` for the `make release VERSION` and `## X.Y.Z` lookups, and the section must be non-empty); `.github/workflows/release.yml` fails without that section, runs `make release`, and publishes `rvm-gauntlet_X.Y.Z_<os>_<arch>`, `checksums.txt`, `LICENSE`, and `THIRD-PARTY-LICENSES.txt` — the first two are the asset names `update` expects (`internal/github/github.go` `Self`), the license files and the `rvm-gauntlet_X.Y.Z.cdx.json` SBOM (`scripts/make-sbom.py`, from `go list -deps` + `go.sum`) ship alongside.
