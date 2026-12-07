# rvm-gauntlet

Go CLI that runs gauntlet on a remote machine. Layout and design: [docs/architecture.md](docs/architecture.md). Provenance ledger: [docs/provenance.md](docs/provenance.md). Contributing (setup, single-test loop, PR gate): [CONTRIBUTING.md](CONTRIBUTING.md). `CLAUDE.md` is a symlink to this file; edit `AGENTS.md` only.

## Gates

- `make check`: gofmt -s -l cmd internal, go vet, `go fix -diff`, `go mod tidy -diff`, shellcheck (`--norc`) on `internal/remote/*.sh`, `PYTHONWARNINGS=error python3 -m py_compile scripts/*.py` (check_changelog/make-sbom/make_sbom_lf_test), `go test ./...` (with `TMPDIR` outside the tree, see `TEST_TMP` in the Makefile), `PYTHONWARNINGS=error python3 scripts/make_sbom_lf_test.py`, and `PYTHONWARNINGS=error python3 scripts/check_changelog.py 0.1.1`; requires `shellcheck`, `python3`, and `git` on PATH (the target names each if missing). The race detector (`make race`, needs a C compiler) is not in the per-push gate: nightly CI and `make release` run it, so every push avoids paying ~3x for a second full suite pass. `make check` vets only the host GOOS; run `make cross` (vet+fix-diff+build of every release target + windows/amd64) after touching GOOS-specific code.
- Single test: `make test-one PKG=./internal/ntfy RUN=TestWaitAddress`.
- A change to `internal/remote/*.sh` needs a rebuild: the scripts are embedded (`//go:embed` in `internal/remote/remote.go`); `make check`/`make build` rebuilds, a plain `go test` also re-embeds.

## Rules

- Never weaken `make check` to pass it; fix the code that fails it.
- A new flag or command lands in its help in the same change: top-level flags and the command list in `usage` (`internal/cli/cli.go`); `wait`/`rm`/`update` flags via `setUsage`/`fs.Usage` (`internal/cli/cmds.go`, `internal/cli/update.go`); `doctor` flags in its `cmdUsage` entry in `internal/cli/cli.go` (it has no FlagSet); new commands add a `cmdUsage` entry or a `setUsage` FlagSet; and the README usage block. The per-command `fs.Usage`/`cmdUsage` strings are the only help for those flags — `usage` repeats only their one-line summaries.
- Secrets (microagent config, session deploy key): upload only over SSH (as `install` does in `internal/cli/run.go`); never put them in a cloud-agent prompt, argv, or a log line. The GitHub token never leaves the local machine; the local SSH private key likewise — only its public half (derived from the private key via `vm.FilePubKey`, never the sibling `.pub` file) goes to a cloud backend.
- Remote commands run in the user's login shell (bash or zsh); quote values zsh expands (e.g. a leading `=`) with `remote.Quote`/`remote.Path` (`internal/remote/remote.go`), e.g. `tmuxTarget` in `internal/cli/cli.go`.
- Releases: push a `## X.Y.Z` CHANGELOG section to main first, then tag `vX.Y.Z` (exact semver, no suffix; the tag is stripped to `X.Y.Z` for the `make release VERSION` and `## X.Y.Z` lookups, and the section must be non-empty); `.github/workflows/release.yml` fails without that section, runs `make release`, and publishes `rvm-gauntlet_X.Y.Z_<os>_<arch>`, `checksums.txt`, `LICENSE`, `THIRD-PARTY-LICENSES.txt`, and `rvm-gauntlet_X.Y.Z.cdx.json` (SBOM, `scripts/make-sbom.py`, from `go list -deps` + `go.sum`); the first two are the asset names `update` expects (`internal/github/github.go` `Self`).
