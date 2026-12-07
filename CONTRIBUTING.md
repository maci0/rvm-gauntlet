# Contributing

## Prerequisites

- Go version from `go.mod` (CI reads it with `go-version-file`; there is no other pin to drift).
- `shellcheck` on PATH (`apt install shellcheck`, `brew install shellcheck`). `make check` names it if missing.
- `git` (tests shell out to it).
- `python3` on PATH — for `make check` (SBOM LF test) and `make release` (`scripts/make-sbom.py` emits the CycloneDX SBOM; stdlib only, no pip installs). The release target names it if missing; the Go unit tests do not need it.
- A C compiler for `make race` (part of `make check`; the shipped binary stays `CGO_ENABLED=0`).

No other services, code generation, or network access needed for the unit tests.

Supported platforms (the claim CI and releases are judged against): local runs on Linux and macOS, amd64 and arm64 (README Install); remote machines (`~/.rvm/<id>/`, `setup.sh`) on Linux x86_64 only — the gauntlet/microagent/Zig assets fetched there are linux/amd64, and setup refuses anything else. A Windows binary is cross-compiled and vetted in CI (`make cross`) but is not a supported local platform: no terminal/SSH-agent semantics are claimed there.

## Build and test

```sh
make help          # list every target
make build         # binary to .scratch/rvm-gauntlet
make test          # all tests (TMPDIR outside the tree, see TEST_TMP in the Makefile)
make check         # full gate CI runs on this host: gofmt -s, vet, go mod tidy, shellcheck, tests, race, SBOM LF (PYTHONWARNINGS=error)
make race          # tests under the race detector (needs a C compiler; part of `make check`)
make cross         # vet+build the CI cross matrix (release targets + windows/amd64); `make check` alone vets only the host GOOS
make fmt           # gofmt -s -w cmd internal
```

Single package or single test (the fast edit-test loop):

```sh
make test-one PKG=./internal/ntfy RUN=TestWaitAddress
make test-one PKG=./internal/cli
go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # equivalent without make
```

`RUN` is a Go test regexp; omit it to run one whole package.

## Before a pull request

Run `make check` (this host) plus `make cross` if you touched GOOS-specific code — together they reproduce `.github/workflows/ci.yml` (`make check` on Linux/macOS and the cross vet/build job), so a green local run means green CI. The nightly schedule job additionally runs `go test -race -count=1 ./...` on main; run it locally after changing concurrent code (`TMPDIR=/tmp/rvm-gauntlet-test-tmp CGO_ENABLED=1 go test -race -count=1 ./...`). Agent rules (flag/command doc rule, embedded-script rebuild, release sequence) live only in [AGENTS.md](AGENTS.md); keep them there, not here.

## Layout

See [docs/architecture.md](docs/architecture.md) for packages and how to add a backend.
