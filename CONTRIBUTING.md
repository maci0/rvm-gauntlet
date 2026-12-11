# Contributing

## Prerequisites

- Go version from `go.mod` (CI reads it via `go-version-file`; there is no other pin).
- `shellcheck` on PATH (`apt install shellcheck`, `brew install shellcheck`); `make check` names it if missing.
- `git` (tests shell out to it).
- `python3` 3.10+ on PATH for `make check` (workflow-shell, test-collection, SBOM LF, makefile-pins, changelog, and the per-step timings) and `make release` (`scripts/make-sbom.py` emits the CycloneDX SBOM and `THIRD-PARTY-LICENSES.txt`; stdlib only, no pip installs), and for the timing summary of `make test`/`make race`. Each target names it if missing.
- A C compiler for `make race` (nightly CI and `make release`, not per-push `make check`; the shipped binary stays `CGO_ENABLED=0`).

The unit tests need no other services, code generation, or network access.

Supported platforms (what CI and releases are judged against): local runs on Linux and macOS, amd64 and arm64 (README Install); remote machines (`~/.sortie/<id>/`, `setup.sh`) on Linux x86_64 only, since the gauntlet/microagent/Zig assets fetched there are linux/amd64 and setup refuses anything else. A Windows binary is cross-compiled and vetted in CI (`make cross`) but is not a supported local platform: no terminal/SSH-agent semantics are claimed there.

## Build and test

```sh
make help          # list every target
make build         # binary to .scratch/sortie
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
go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # bare form: no hermetic flags, no TMPDIR pin
TMPDIR=/tmp/sortie-test-tmp go test ./internal/vm/ -run TestKnownHostsAlgorithms -v   # …with TMPDIR outside the tree, like make
```

The bare `go test` form works on Linux/macOS (default `TMPDIR` is already outside the tree) but is **not** equivalent to `make test-one`: it builds without the tailcat `ts_omit_*` tags, `-mod=readonly` and the pinned proxy/sumdb, and reuses cached results (no `-count=1`), so a bare pass can fail in CI and vice versa. Use `make test-one` when a result must match CI. `make test-one`, `make test` and `make race` all pass `-count=1`, so a cached pass cannot hide a failure or race between runs.

`PKG` is required: without it `make test-one` fails with guidance instead of running the whole suite (that is `make test`). `RUN` is a Go test regexp; omit it to run the whole package. A `RUN` matching no test fails the target instead of passing with nothing run; check the name.

## Before a pull request

`make check` also runs `scripts/check_test_collection.py`: a test behind a build tag no gate builds runs nowhere yet passes every binary, so the guard compiles each test binary for linux/darwin/windows and requires every declared Test/Fuzz/Benchmark/Example to appear in a collected set (`go tool nm`) or be allowlisted there with a reason.

Run `make check` (this host), plus `make cross` if you touched GOOS-specific code. Together they reproduce `.github/workflows/ci.yml` (`make check` on Linux/macOS and the cross vet/build job), so green locally means green CI. The nightly schedule job on main also runs `make race` (prints its wall time and any skips, keeps `.scratch/race-output.txt`; CI uploads it per run, and uploads `test-output-<os>-<sha>` from each `make check` leg) and `make vuln` (pinned govulncheck from go.mod, reachable-CVE scan of the compiled set). Run `make race` locally after changing concurrent code, not a bare `go test -race …`, which lacks the Makefile's CI pins (tailcat build tags, `-mod=readonly`, proxy/sumdb, `TMPDIR`) and can pass locally yet fail in CI, or the reverse. Agent rules (flag/command doc rule, embedded-script rebuild, release sequence) live only in [AGENTS.md](AGENTS.md); keep them there.

## Layout

See [docs/architecture.md](docs/architecture.md) for packages and how to add a backend.
