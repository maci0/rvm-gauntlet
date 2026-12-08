# Contributing

## Prerequisites

- Go version from `go.mod` (CI reads it with `go-version-file`; there is no other pin to drift).
- `shellcheck` on PATH (`apt install shellcheck`, `brew install shellcheck`). `make check` names it if missing.
- `git` (tests shell out to it).
- `python3` (3.10 or newer) on PATH — for `make check` (SBOM LF test) and `make release` (`scripts/make-sbom.py` emits the CycloneDX SBOM; stdlib only, no pip installs). The release target names it if missing; the Go unit tests do not need it.
- A C compiler for `make race` (nightly CI and `make release`, not the per-push `make check`; the shipped binary stays `CGO_ENABLED=0`).

No other services, code generation, or network access needed for the unit tests.

Supported platforms (the claim CI and releases are judged against): local runs on Linux and macOS, amd64 and arm64 (README Install); remote machines (`~/.rvm/<id>/`, `setup.sh`) on Linux x86_64 only — the gauntlet/microagent/Zig assets fetched there are linux/amd64, and setup refuses anything else. A Windows binary is cross-compiled and vetted in CI (`make cross`) but is not a supported local platform: no terminal/SSH-agent semantics are claimed there.

## Build and test

```sh
make help          # list every target
make build         # binary to .scratch/rvm-gauntlet
make test          # all tests (TMPDIR outside the tree, see TEST_TMP in the Makefile)
make check         # full gate CI runs on this host: gofmt -s, vet, go fix -diff, go mod tidy, shellcheck, workflow-shell, py-compile, tests, test-collection, SBOM LF + makefile-pins + changelog self-check (PYTHONWARNINGS=error)
make race          # tests under the race detector (needs a C compiler; nightly CI + `make release`, not in `make check`)
make cross         # vet+fix-diff+build the CI cross matrix (release targets + windows/amd64); `make check` alone vets only the host GOOS
make fmt           # gofmt -s -w cmd internal
```

Single package or single test (the fast edit-test loop):

```sh
make test-one PKG=./internal/ntfy RUN=TestWaitAddress
make test-one PKG=./internal/cli
go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # bare form — no hermetic flags, no TMPDIR pin
TMPDIR=/tmp/rvm-gauntlet-test-tmp go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # …with TMPDIR outside the tree, like make
```

The bare `go test` form works on Linux/macOS (default `TMPDIR` is already outside the tree) but is **not** equivalent to `make test-one`: it builds without the tailcat `ts_omit_*` tags, without `-mod=readonly` and the pinned proxy/sumdb, and with cached results (`-count=1` omitted) — a bare pass can fail in CI and vice versa. `make test-one` pins `TMPDIR` and the hermetic flags, so prefer it when a result must match CI exactly. `make test-one`, `make test` and `make race` all pass `-count=1`, so none reuse cached results — a cached pass cannot hide a failure or race between runs.

`PKG` is required (`make test-one` without it fails with guidance instead of silently running the whole suite — that is `make test`). `RUN` is a Go test regexp; omit it to run one whole package. A `RUN` matching no test fails the target instead of passing with nothing run — check the name when it does.

## Before a pull request

`make check` also runs `scripts/check_test_collection.py`: a test declared behind a build tag no gate builds runs nowhere and still passes every binary, so the guard compiles each test binary for linux/darwin/windows and requires every declared Test/Fuzz/Benchmark/Example to appear in a collected set (`go tool nm`), or be allowlisted with a reason there.

Run `make check` (this host) plus `make cross` if you touched GOOS-specific code — together they reproduce `.github/workflows/ci.yml` (`make check` on Linux/macOS and the cross vet/build job), so a green local run means green CI. The nightly schedule job additionally runs the race suite (`make race`, which prints its wall time and any skips and keeps `.scratch/race-output.txt`; CI uploads it per run, and uploads `test-output-<os>-<sha>` from each `make check` leg) and `make vuln` (pinned govulncheck from go.mod, reachable-CVE scan of the compiled set) on main; run race locally after changing concurrent code (`make race`). Use the make target, not a bare `go test -race …`: the Makefile pins the tailcat build tags, `-mod=readonly`, proxy/sumdb and `TMPDIR` that CI uses, so a bare invocation can pass locally yet fail in CI (or the reverse). Agent rules (flag/command doc rule, embedded-script rebuild, release sequence) live only in [AGENTS.md](AGENTS.md); keep them there, not here.

## Layout

See [docs/architecture.md](docs/architecture.md) for packages and how to add a backend.
