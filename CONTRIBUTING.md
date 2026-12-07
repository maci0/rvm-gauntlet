# Contributing

## Prerequisites

- Go version from `go.mod` (CI reads it with `go-version-file`; there is no other pin to drift).
- `shellcheck` on PATH (`apt install shellcheck`, `brew install shellcheck`). `make check` names it if missing.
- `git` (tests shell out to it).

No other services, code generation, or network access needed for the unit tests.

## Build and test

```sh
make help          # list every target
make build         # binary to .scratch/rvm-gauntlet
make test          # all tests
make check         # full gate CI runs: gofmt, go vet, shellcheck, tests
make fmt           # gofmt -w cmd internal
```

Single package or single test (the fast edit-test loop):

```sh
make test-one PKG=./internal/ntfy RUN=TestWaitAddress
make test-one PKG=./internal/cli
go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # equivalent without make
```

`RUN` is a Go test regexp; omit it to run one whole package.

## Before a pull request

Run `make check` — it is exactly what `.github/workflows/ci.yml` runs, so a green local run means green CI. Notes:

- A new flag or command lands in `usage` (`internal/cli/cli.go`) and the README in the same change.
- Changes to `internal/remote/*.sh` are embedded (`//go:embed`); rebuild after editing them (`make build` or `make check` covers it via the tests).
- Releases: tag `vX.Y.Z` on main with a matching `## X.Y.Z` section in `CHANGELOG.md`; `.github/workflows/release.yml` fails without it.

## Layout

See [docs/architecture.md](docs/architecture.md) for packages and how to add a backend.
