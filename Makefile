# Hermetic, reproducible build: pin the toolchain to go.mod (`go 1.27.4`, so a go.mod bump
# moves every build together), refuse to drift from go.sum, and strip VCS/build-path noise
# (vcs.revision/vcs.time/vcs.modified/pseudo-version change the binary with commit, dirty
# tree, or checkout path). CGO off matches the release build: `make build` must not produce
# a dynamically linked binary the shipped artifacts never are. GOFLAGS is dropped so an
# ambient value cannot silently redo flags; GOOS/GOARCH are pinned to the host so an ambient
# GOOS=windows cannot silently cross-compile `make build` (cross/release set them explicitly
# per target); GOEXPERIMENT/GOINSECURE are emptied so an ambient experiment or insecure
# fetch cannot change the binary or skip verification; LC_ALL=C/TZ=UTC pin sort and dates
# in glue. GOAMD64/GOARM64, GODEBUG, GOFIPS140 and GOWORK are likewise ignored-on-ambient:
# an ambient GOAMD64=v3 silently retargets amd64 codegen, an ambient GODEBUG flips runtime
# defaults, GOFIPS140 switches the crypto backend, and an ambient GOWORK (or a stray
# go.work in a parent directory) pulls `use`/`replace` directives the committed go.mod
# never had (including a module whose hashes are absent from go.sum, bypassing the lock).
# GOMODCACHE is pinned to the toolchain-derived default below (blank it to derive:
# `go env GOMODCACHE` with it unset and GOENV=off): an ambient GOMODCACHE — e.g. a
# pre-seeded cache whoever set the environment planted — is trusted without a
# go.sum re-hash, so tampered module source in it compiles silently into the binary
# while GOPROXY/GOSUMDB pins only govern fresh downloads. A deliberate cache
# location stays available as `make build GOMODCACHE=/path` (command line beats
# `:=`), never as ambient environment. GOPATH alone cannot redirect modules
# once GO111MODULE=on and GOMODCACHE is pinned.
# VERSION is the release version: the environment must not set it (`?=` would let
# VERSION=x leak into `make build`), so it comes only from the command line (`make release
# VERSION=x`); LDFLAGS is likewise command-line only — `override` would be needed to beat
# an environment value, and an environment LDFLAGS could redo flags.
# GOENV=off below ignores the per-user `go env -w` file: exported empty
# GOAMD64/GOPROXY/etc. do NOT beat it for variables the Makefile does
# not export (e.g. a file GOAMD64=v3 silently retargeted codegen despite
# `export GOAMD64 :=`), and it also covers variables never named here.
# GOROOT/GOTMPDIR are unexported (not pinned to a derived path): go resolves
# its own root from the executable — including the GOTOOLCHAIN-downloaded
# tree of an older local go — and an ambient GOROOT=/bogus or
# GOTMPDIR=/nonexistent otherwise fails every recipe at parse/run. GO111MODULE=on
# refuses ambient GOPATH mode, which ignores go.mod/go.sum entirely.
# `go 1.27.4` in go.mod is the single pin: GOTOOLCHAIN=go1.27.4 derives from it below.
export GOENV := off
export GO111MODULE := on
unexport GOROOT
unexport GOTMPDIR
VERSION := dev
# -bindnow: full RELRO on the PIE ELF (BIND_NOW + NOW flags, verified by
# scripts/makefile_pins_test.py); partial RELRO left the GOT lazy-bound.
LDFLAGS := -s -w -bindnow -X main.version=$(VERSION)
# Preflight before any `go` shell-out below (HOST_OS/HOST_ARCH, LOCAL_GO): on
# a machine without Go those $(shell ...) calls would otherwise fail with a
# bare `go: not found` and then the misleading `cannot parse go version`
# below, burying the real problem. `help` (explicit, or bare `make` via the
# .DEFAULT_GOAL below) is the only goal allowed to run go-less; every other
# goal errors here with the pinned version named. Runs before GO_VERSION is
# derived, so the message reads it straight from go.mod.
ifeq ($(filter-out help,$(MAKECMDGOALS)),)
# help-only: skip the missing-go error (the block below is its inverse).
else
# `command -v` exits 127 (not 1) when the command is missing in dash/sh and
# some shells, so accept any non-zero exit as missing — the original
# `==0` success test at the older-Go check below is the real gate.
ifneq ($(shell command -v go >/dev/null 2>&1; echo $$?),0)
$(error go not found on PATH; this repo pins Go $(shell sed -n 's/^go \([^ ]*\).*/\1/p' go.mod) in go.mod — install it (https://go.dev/dl/) and re-run; CONTRIBUTING.md lists all prerequisites)
endif
endif
GO_VERSION := $(shell sed -n 's/^go \([^ ]*\).*/\1/p' go.mod)
export GOTOOLCHAIN := go$(GO_VERSION)
# tailcat pulls in tailscale.com as a library; its official build-tags.txt
# (ReleaseTags in tailcat's internal/buildtags, for the pinned tailcat
# version in go.mod) omits every tailscale.com feature tailcat-the-library
# does not need (dns, serve, webclient, aws, cloud, ...), shrinking the
# binary ~16% and cutting the linked attack surface. Keep this list in
# sync with build-tags.txt when bumping tailcat. Via GOFLAGS so every
# go invocation here (build/vet/test/list, all GOOS) sees the same tags;
# plain `go test` outside make builds without them (larger, same behavior).
TAILCAT_TAGS := ts_omit_ace,ts_omit_acme,ts_omit_advertiseexitnode,ts_omit_advertiseroutes,ts_omit_appconnectors,ts_omit_aws,ts_omit_bird,ts_omit_cachenetmap,ts_omit_captiveportal,ts_omit_capture,ts_omit_cliconndiag,ts_omit_clientmetrics,ts_omit_clientupdate,ts_omit_cloud,ts_omit_colorable,ts_omit_completion,ts_omit_completion_scripts,ts_omit_conn25,ts_omit_connreject,ts_omit_debug,ts_omit_debugeventbus,ts_omit_debugportmapper,ts_omit_desktop_sessions,ts_omit_dns,ts_omit_dnsresolvecache,ts_omit_doctor,ts_omit_drive,ts_omit_exitnodehealth,ts_omit_favorites,ts_omit_flashappliance,ts_omit_health,ts_omit_hujsonconf,ts_omit_identityfederation,ts_omit_ipnbus,ts_omit_iptables,ts_omit_kube,ts_omit_linkspeed,ts_omit_linuxdnsfight,ts_omit_listenrawdisco,ts_omit_logtail,ts_omit_netlog,ts_omit_networkmanager,ts_omit_oauthkey,ts_omit_osrouter,ts_omit_outboundproxy,ts_omit_peerapiclient,ts_omit_peerapiserver,ts_omit_portlist,ts_omit_portmapper,ts_omit_posture,ts_omit_relayserver,ts_omit_remoteconfig,ts_omit_resolved,ts_omit_routecheck,ts_omit_runtimemetrics,ts_omit_sdnotify,ts_omit_serve,ts_omit_serviceclientprefs,ts_omit_synology,ts_omit_syslog,ts_omit_syspolicy,ts_omit_systray,ts_omit_taildrop,ts_omit_tailnetlock,ts_omit_tap,ts_omit_tpm,ts_omit_tundevstats,ts_omit_unixsocketidentity,ts_omit_useexitnode,ts_omit_usermetrics,ts_omit_useroutes,ts_omit_wakeonlan,ts_omit_webbrowser,ts_omit_webclient
export GOFLAGS := -mod=readonly -tags=$(TAILCAT_TAGS)
# Pin module fetching to the public proxy + checksum DB: an ambient GOPROXY /
# GOSUMDB / GOPRIVATE / GONOPROXY / GONOSUMDB (environment or `go env -w`) could
# otherwise redirect fetches to a mirror, fetch direct VCS, or skip sum-DB
# verification, so two machines build against different module sources from
# the same go.sum. Empty GOPRIVATE/GONOPROXY/GONOSUMDB leave no bypass path.
# No `direct` fallback: a proxy miss must fail (and -mod=readonly then
# refuses the build), never silently fetch by VCS from the origin host,
# which is mutable content for the same version string.
export GOPROXY := https://proxy.golang.org
export GOSUMDB := sum.golang.org
# Pinned empties are set per-probe below, not inherited: a `$(shell)` probe runs
# with the ambient environment even after `export VAR :=` (make applies exports
# to recipes, not to parse-time shells), so an ambient GOEXPERIMENT=/GOARM64=
# banana or GOFIPS140=only — values the go tool validates at startup — would
# fail the probe with a misleading "cannot derive" while recipes ran pinned.
# Derived, not hardcoded: blank GOMODCACHE (with GOENV=off) makes `go env` report
# the toolchain default ($GOPATH/pkg/mod), so the pin follows the user's GOPATH
# derivation without honoring an ambient GOMODCACHE. Read before it is exported.
# GOROOT/GOWORK are likewise cleared for this probe only, and GOTOOLCHAIN is set
# to the same go.mod-derived pin recipes use: an ambient GOROOT=/bogus (unexported
# for recipes below) would otherwise fail the probe itself, an ambient GOWORK
# workspace could re-pin the cache, and GOTOOLCHAIN=local would refuse an older
# local go that the pinned toolchain would otherwise download.
GOMODCACHE := $(shell GOAMD64= GOARM64= GODEBUG= GOEXPERIMENT= GOFIPS140= GOMODCACHE= GOROOT= GOTOOLCHAIN=go$(GO_VERSION) GOWORK=off GOENV=off go env GOMODCACHE 2>/dev/null)
# `help` (and the bare-`make` default goal, also `help` below) must survive
# a go-less PATH: the preflight above already exempts it, so do not error
# here either — an empty pin is harmless when no recipe shells out to go.
ifeq ($(filter-out help,$(MAKECMDGOALS)),)
else ifeq ($(GOMODCACHE),)
$(error cannot derive GOMODCACHE from `go env` (is go on PATH?))
endif
export GOMODCACHE := $(GOMODCACHE)
export GOPRIVATE :=
export GONOPROXY :=
export GONOSUMDB :=
export GOEXPERIMENT :=
export GOINSECURE :=
# Host target for `make build`/`test`/`check`: pin GOOS/GOARCH to the build host so an
# ambient cross-compile env cannot silently change what `make build` produces. Derived
# from `go env` with GOOS/GOARCH blanked (blank means host), so it follows the toolchain
# rather than host `uname` spellings. `cross`/`release` override per target explicitly.
# 2>/dev/null: the help-only goal runs go-less and must not leak `go: not found`.
HOST_OS := $(shell GOAMD64= GOARM64= GODEBUG= GOEXPERIMENT= GOFIPS140= GOOS= GOARCH= go env GOHOSTOS 2>/dev/null)
HOST_ARCH := $(shell GOAMD64= GOARM64= GODEBUG= GOEXPERIMENT= GOFIPS140= GOOS= GOARCH= go env GOHOSTARCH 2>/dev/null)
export GOOS := $(HOST_OS)
export GOARCH := $(HOST_ARCH)
export CGO_ENABLED := 0
export LC_ALL := C
export TZ := UTC
# Baseline instruction sets and runtime/crypto defaults: blank means the toolchain
# default (v1 for amd64/arm64, no GODEBUG overrides, no FIPS backend), so nothing
# ambient — environment or `go env -w` — can silently change the binary. GOWORK=off
# ignores any ambient/parent go.work, keeping the build on the committed go.mod/go.sum.
export GOAMD64 :=
export GOARM64 :=
export GODEBUG :=
export GOFIPS140 :=
export GOWORK := off
# Honor an explicitly supplied SOURCE_DATE_EPOCH (reproducible-builds.org): Go stamps
# buildvcs data from it when enabled, so pinning it here too keeps any future
# -buildvcs=true build reproducible instead of silently time-dependent. An empty
# ambient value is replaced with a fixed epoch; a real one is preserved verbatim.
# With -buildvcs=false the shipped binary does not embed it today.
ifeq ($(SOURCE_DATE_EPOCH),)
export SOURCE_DATE_EPOCH := 0
endif
ifeq ($(GO_VERSION),)
$(error cannot parse go version from go.mod (no `go X.Y.Z` line found; is go.mod present and unmodified?))
endif
# Older-local-Go hint for the clean-clone case: name the pin instead of
# leaving `go.mod requires go >= X` as the first error. The missing-Go
# error itself fires earlier (above GO_VERSION); `help` (explicit or the
# bare-`make` default) is the only goal allowed to run go-less. The
# command -v guard stays as belt-and-braces for the help goal and exotic
# shells whose command -v differs.
ifneq ($(filter-out help,$(MAKECMDGOALS)),)
ifeq ($(shell command -v go >/dev/null 2>&1; echo $$?),0)
LOCAL_GO := $(shell GOAMD64= GOARM64= GODEBUG= GOEXPERIMENT= GOFIPS140= GOTOOLCHAIN=local go version 2>/dev/null | sed -n 's/.*go\([0-9.]*\).*/\1/p')
ifneq ($(LOCAL_GO),)
# Version compare in awk, not `sort -V`: BSD sort (stock macOS, a claimed
# platform) has no -V, so the warning silently never fired there.
LOCAL_OLDER := $(shell awk -v a='$(LOCAL_GO)' -v b='$(GO_VERSION)' 'BEGIN{n=split(a,x,"."); m=split(b,y,"."); if(m>n)n=m; for(i=1;i<=n;i++){u=(i in x)?x[i]+0:0; v=(i in y)?y[i]+0:0; if(u<v){print 1; exit} if(u>v){print 0; exit}} print 0}')
ifeq ($(LOCAL_OLDER),1)
$(warning local Go $(LOCAL_GO) is older than the go.mod pin $(GO_VERSION); if GOTOOLCHAIN=local blocks the auto-download, install Go $(GO_VERSION) (see CONTRIBUTING.md Prerequisites) or unset GOTOOLCHAIN)
endif
endif
endif
endif
# `make release` without VERSION would otherwise run the full check+race gate
# and then silently name every asset rvm-gauntlet_dev_*; fail at parse time.
ifeq ($(MAKECMDGOALS),release)
ifeq ($(VERSION),dev)
$(error make release: VERSION is required (e.g. make release VERSION=0.1.0); the default 'dev' would silently name every asset rvm-gauntlet_dev_* and stamp the binary dev — CI passes the tag-stripped version)
endif
endif
SCRATCH := $(CURDIR)/.scratch
# Test tempdirs must live outside the tree: with TMPDIR under .scratch/ inside this repo, a test
# that chdirs to its tempdir is still inside the checkout, so git discovery finds this repo instead
# of "outside a repo" (and a dirty tree here also fails repo checks). The fallback is the
# platform temp root (go env directory via TMPDIR/TEMP/TMP, else /tmp on POSIX hosts), never a
# hardcoded /tmp on Windows where it does not exist.
TEST_TMP := $(if $(TMPDIR),$(TMPDIR),$(if $(TEMP),$(TEMP),$(if $(TMP),$(TMP),/tmp)))/rvm-gauntlet-test-tmp
# go build -o sink for `cross`: /dev/null does not exist on Windows cmd/PowerShell hosts.
ifeq ($(OS),Windows_NT)
NULL_BIN := NUL
else
NULL_BIN := /dev/null
endif
PKG ?=
# Empty by default: `make test-one` without PKG must fail with guidance, not
# silently run the whole suite (go test's ./... default) — `make test` is that.
RUN ?=

.PHONY: build check cross fmt help race test test-one release vuln

# Bare `make` lists the targets instead of silently building: the first
# thing a fresh clone runs is `make`, and discovering `make help` (or the
# single-test loop) should not require knowing it exists. `help` is the
# only goal allowed to run go-less (preflight above), so the default also
# works before Go is installed — where it names the pin to install.
.DEFAULT_GOAL := help

help:
	@echo "make build      build binary to .scratch/rvm-gauntlet"
	@echo "make fmt        gofmt -s -w cmd internal"
	@echo "make test       run all tests uncached (TMPDIR outside the tree, see TEST_TMP)"
	@echo "make test-one   one package/test: make test-one PKG=./internal/ntfy RUN=TestWaitAddress"
	@echo "make race       tests under -race (needs a C compiler; nightly CI, not part of check)"
	@echo "make check      full CI gate (timed): gofmt -s, go vet, go fix -diff, mod tidy, shellcheck, workflow-shell, py-compile, tests, test-collection, SBOM LF, makefile-pins, changelog self-check"
	@echo "make cross      vet+build the CI cross matrix (release targets + windows/amd64)"
	@echo "make vuln       reachable-vuln scan (pinned govulncheck; nightly CI, not in check)"
	@echo "make release    build dist/ binaries for VERSION (as CI does on a tag): make release VERSION=0.1.0"

build:
	mkdir -p $(SCRATCH)
	go build -trimpath -buildvcs=false -buildmode=pie -ldflags '$(LDFLAGS)' -o $(SCRATCH)/rvm-gauntlet ./cmd/rvm-gauntlet

fmt:
	gofmt -s -w cmd internal

# test runs go test -v into $(SCRATCH)/test-output.txt (CI keeps it as an artifact), prints
# the output, then the slowest tests and any skips, and exits with go test's status. -v is
# what makes per-test times visible at all; a bare go test prints only per-package times.
# -count=1 disables the result cache: a cached package prints no per-test lines and
# "(cached)", so the slowest/skips summaries below would silently describe an older run.
# Subtest results are indented (`    --- PASS: TestX/sub (0.00s)`), so the greps must
# not anchor at line start or they miss subtests — slowest included — and any subtest skip.
# Gate timing prints elapsed time and step times (per-step monotonic-clock deltas:
# `python3 time.monotonic()` integer seconds — `date +%s` wall deltas go negative
# or huge on an NTP step / manual clock change mid-gate; monotonic cannot)
# so a run's duration is kept in the log without a history store; CI job/step times
# remain the record across runs. The skips line separates `[no test files]` packages
# (printed as `? pkg [no test files]`, not a skipped test) from `--- SKIP` lines, so
# "no test files" never masquerades as a test skip count.
test:
	mkdir -p $(SCRATCH) $(TEST_TMP)
	@start=$$(python3 -c 'import time; print(int(time.monotonic()))'); \
	TMPDIR=$(TEST_TMP) go test -v -count=1 ./... > $(SCRATCH)/test-output.txt 2>&1; ec=$$?; \
	cat $(SCRATCH)/test-output.txt; \
	echo "--- gate timing ---"; \
	if [ $$ec -ne 0 ]; then echo "test: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s (FAILED) (go test -v -count=1 ./...)"; else echo "test: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s (go test -v -count=1 ./...)"; fi; \
	echo "--- slowest tests ---"; \
	grep -E -- '--- (PASS|FAIL|SKIP):' $(SCRATCH)/test-output.txt | sed 's/.*(\([0-9.]*\)s).*/\1 &/' | sort -nr | head -n 10 | cut -d' ' -f2-; \
	grep -qE -- '--- (PASS|FAIL|SKIP):' $(SCRATCH)/test-output.txt || echo "(no per-test result lines; suite produced no test times)"; \
	echo "--- skips (--- SKIP lines; [no test files] packages listed separately) ---"; \
	grep -E -- '--- SKIP' $(SCRATCH)/test-output.txt || echo "(no --- SKIP lines)"; \
	grep -E -- 'no test files' $(SCRATCH)/test-output.txt || echo "(every package has tests)"; \
	exit $$ec

test-one:
	@test -n "$(PKG)" || { echo "make test-one: PKG is required (e.g. make test-one PKG=./internal/ntfy RUN=TestWaitAddress); without it go test would run the whole suite — use 'make test' for that" >&2; exit 1; }
	@test -n "$(RUN)" || { echo "make test-one: RUN is empty; running all tests in $(PKG) (set RUN=TestName to run one test)"; }
	mkdir -p $(TEST_TMP)
	@out=$$(TMPDIR=$(TEST_TMP) go test $(PKG) -run '$(RUN)' -v -count=1 2>&1); ec=$$?; \
	printf '%s\n' "$$out"; \
	if [ $$ec -eq 0 ] && [ -n "$(RUN)" ] && ! printf '%s\n' "$$out" | grep -qE -- '^(=== RUN|--- (PASS|FAIL|SKIP):) '; then \
		echo "make test-one: no test matched RUN='$(RUN)' in $(PKG) (go test passed with nothing run); check the test name" >&2; ec=1; \
	fi; \
	exit $$ec

# race runs the suite under the race detector (requires CGO; the shipped
# binary stays CGO_ENABLED=0). Not part of the per-push `check` gate: it
# re-runs the whole suite at ~3x cost, so per-push and nightly CI both run
# it on a schedule instead (nightly race job in ci.yml, plus `make release`,
# whose target depends on `check` and adds `race` before building). Locally,
# run `make race` after changing concurrent code. Findings are failures,
# never suppressed. -count=1 keeps it uncached (like `test`) so a cached
# pass cannot hide a race. Like `test` it runs -v into
# $(SCRATCH)/race-output.txt (CI keeps it as an artifact) and prints its
# elapsed time, slowest tests (same empty-note guard as `test`, so a crash
# before any test reports no times instead of a blank section) and any
# skips: without -v the race run records no per-test
# times and hides every skip behind one package line.
race:
	@command -v gcc >/dev/null 2>&1 || command -v cc >/dev/null 2>&1 || command -v clang >/dev/null 2>&1 || { echo "make race: no C compiler on PATH (gcc/cc/clang); install one (apt install build-essential, or xcode-select --install) and re-run" >&2; exit 1; }
	mkdir -p $(SCRATCH) $(TEST_TMP)
	@start=$$(python3 -c 'import time; print(int(time.monotonic()))'); \
	TMPDIR=$(TEST_TMP) CGO_ENABLED=1 go test -v -race -count=1 ./... > $(SCRATCH)/race-output.txt 2>&1; ec=$$?; \
	cat $(SCRATCH)/race-output.txt; \
	echo "--- gate timing ---"; \
	if [ $$ec -ne 0 ]; then echo "race: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s (FAILED) (go test -v -race -count=1 ./...)"; else echo "race: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s (go test -v -race -count=1 ./...)"; fi; \
	echo "--- slowest tests (race) ---"; \
	grep -E -- '--- (PASS|FAIL|SKIP):' $(SCRATCH)/race-output.txt | sed 's/.*(\([0-9.]*\)s).*/\1 &/' | sort -nr | head -n 10 | cut -d' ' -f2-; \
	grep -qE -- '--- (PASS|FAIL|SKIP):' $(SCRATCH)/race-output.txt || echo "(no per-test result lines; suite produced no test times)"; \
	echo "--- skips (race; --- SKIP lines; [no test files] packages separately) ---"; \
	grep -E -- '--- SKIP' $(SCRATCH)/race-output.txt || echo "(no --- SKIP lines)"; \
	grep -E -- 'no test files' $(SCRATCH)/race-output.txt || echo "(every package has tests)"; \
	exit $$ec

# vuln scans the compiled module set for reachable known vulnerabilities.
# govulncheck is pinned as a direct require (internal/tools) so go.sum
# verifies the exact binary — never a floating @latest fetch. It needs
# the network (vuln DB), so like `race` it is nightly CI + manual, not
# the per-push `check` gate (which must stay hermetic/offline-capable).
# GOFLAGS must preserve the exported tailcat ts_omit_* tags: replacing it
# with just -mod=readonly would scan the untagged superset (features the
# shipped binary omits, e.g. ts_omit_dns/serve) and report CVEs in code
# that never ships — or miss the exact shipped set the SBOM/release claim.
vuln:
	GOFLAGS="-mod=readonly -tags=$(TAILCAT_TAGS)" go run golang.org/x/vuln/cmd/govulncheck ./...

# check runs the cheap checks first (gofmt, vet, shellcheck), then the tests, so a
# formatting or lint failure stops the gate in seconds instead of after the test run.
# The race suite is deliberately not in this per-push gate (see `race` above):
# measured on this host the plain suite is ~6s and the race re-run ~14s, so
# every push paid ~3x for a second full pass; the nightly job and `make
# release` still run it, so a race still fails the release and the schedule.
# gofmt -s (simplifications the tree already satisfies) is scoped to cmd/ and internal/:
# `gofmt -s -l .` also lists generated files elsewhere in the tree, so a second
# `make check` could fail on a clean tree. Tests also keep TMPDIR outside the
# tree (see TEST_TMP) so their tempdirs never sit inside this repo.
# vet runs every analyzer: naming any analyzer explicitly (e.g. -composites) makes vet
# run ONLY the named analyzers, silently dropping the default defect checks (printf,
# stringintconv, copylocks, ...). Composites and unusedresult are defaults too (unkeyed
# cross-package struct literals and dropped errors/results), so plain `go vet ./...`
# covers them. The cross job in ci.yml runs the same plain `go vet ./...` per GOOS, so
# local `make check` and CI vet identical analyzer sets on every shipped host.
# `go fix -diff` covers cmd/fix: it exits non-zero when an autofixable analyzer
# (errorsastype, stringsseq, slicescontains, minmax, rangeint, ...) would rewrite
# the tree, so a pending modernization fails the gate instead of accumulating
# silently; the fix is `go fix ./...` (Makefile GOFLAGS/tags applied). A
# conflicting pair of fixes on one node (e.g. stringsseq vs slicescontains on a
# Split loop) also exits non-zero with "fixes skipped" on stderr and no diff:
# resolve that loop by hand to one form, as here.
# `go mod tidy -diff` fails when go.mod/go.sum are not the tidy output of the tree:
# dependabot bumps go.mod weekly, and a bump that leaves stale requirements or
# missing sums would otherwise pass readonly builds until an unrelated change
# breaks tidiness. PYTHONWARNINGS=error promotes Python warnings (ResourceWarning
# for unclosed files, SyntaxWarning, DeprecationWarning) in the SBOM scripts to
# gate failures instead of ignorable stderr noise.
# shellcheck runs at -S style (the strictest severity; the default is warning)
# plus the optional checks the tree already passes: masked-return and
# set-e-suppression detection catch real defects, the rest are hygiene the
# scripts already satisfy. One pass covers every shell file the gate owns
# (internal/remote/*.sh + scripts/rvm-git-safe.sh) so no file is exempted
# by a second, divergent flag list; check-unassigned-uppercase rides that
# same pass only for rvm-git-safe.sh in a follow-up line because run.sh/
# setup.sh read vars rendered into the sourced vars file by rvm-gauntlet.
# require-double-brackets rides that same rvm-only pass: rvm-git-safe.sh is
# #!/bin/sh, where shellcheck's check does not fire, so it passes today and
# a future bash-style edit introducing [ stays gated. It is not enabled on
# the main pass: run.sh/setup.sh (bash) still use [ throughout.
# Not enabled, verified to fail on this tree: require-variable-braces
# (mass style rewrite). add-default-case is enabled:
# every case carries an explicit *) arm (empty where fall-through is
# intended), so a new case without one fails the gate instead of silently
# ignoring the unmatched value.
# --norc keeps a stray .shellcheckrc (local or $HOME) from silently disabling
# checks the gate promises; the enable list above is the whole configuration.
# Workflow run blocks get the same shellcheck (scripts/check_workflow_shell.py,
# stdlib extraction, fails loudly on an unrecognized run form): release.yml's
# publish guard was an A && B || C chain no gate saw.
# Python gate: `PYTHONWARNINGS=error python3 -m py_compile` over scripts/*.py and the
# embedded Python launch profiles (internal/remote/*.py)
# fails on syntax/warning regressions in every script, not only the two the
# gate executes (make-sbom.py runs only at release; a syntax break there
# otherwise surfaces after the tag push). py_compile writes __pycache__ beside
# the scripts, already gitignored.
# vet/shellcheck run in a subshell whose exit status is the check's, so a vet or
# shellcheck failure stops the gate (each recipe line otherwise ends with the timing
# echo, which would mask the failure and report success on a partial gate).
# Steps run in parallel batches (gofmt alone first, then the lint/tool batch,
# then the tests, then the python-gate batch): every step in a batch runs to
# completion with its output buffered to its own file, prints in fixed step
# order with its own elapsed time, and any step failure fails the gate before
# the next batch starts -- a pass still means every check passed. Buffering
# keeps the log un-interleaved; the batch members share no output path and
# write nothing the others read (all are read-only diff/lint modes).
# Every step prints its elapsed (monotonic) time (and (FAILED) on failure), py-compile and
# changelog included, so the kept log shows where the gate spent its time
# and which step failed without reconstructing it from other steps' deltas.
check:
	@command -v shellcheck >/dev/null || { echo "make check: shellcheck not found on PATH; install it (apt install shellcheck, or brew install shellcheck) and re-run" >&2; exit 1; }
	@command -v python3 >/dev/null || { echo "make check: python3 not found on PATH; install it (apt install python3, or brew install python3) and re-run (needed for the SBOM LF test at the end of this gate)"; exit 1; }
	@python3 -c 'import sys; sys.exit(0 if sys.version_info >= (3, 10) else 1)' || { echo "make check: python3 is older than 3.10 (this repo's gate scripts require 3.10+; see CONTRIBUTING.md Prerequisites); install a newer python3 and re-run" >&2; exit 1; }
	@command -v git >/dev/null || { echo "make check: git not found on PATH; install it (apt install git, or brew install git) and re-run (tests shell out to it)"; exit 1; }
	@check_start=$$(python3 -c 'import time; print(int(time.monotonic()))'); start=$$check_start; \
	echo "--- gate timing ---"; \
	fmtout=$$(gofmt -s -l cmd internal 2>&1); fmt_ec=$$?; if [ $$fmt_ec -ne 0 ] || [ -n "$$fmtout" ]; then printf '%s\n' "$$fmtout"; echo "gofmt: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s (FAILED)"; exit 1; fi; \
	echo "gofmt: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - start ))s"; \
	mkdir -p $(SCRATCH); gd=$(SCRATCH)/.gate.$$$$; mkdir -p "$$gd"; trap 'rm -rf "$$gd"' EXIT; \
	gate_run() { _n=$$1; shift; _s=$$(python3 -c 'import time; print(int(time.monotonic()))'); "$$@" >"$$gd/$$_n.out" 2>&1; _e=$$?; echo "$$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - _s )) $$_e" >"$$gd/$$_n.res"; }; \
	gate_wait() { failed=0; for spec in $$1; do _n=$${spec%%:*}; _p=$${spec##*:}; wait $$_p; read _d _e <"$$gd/$$_n.res"; cat "$$gd/$$_n.out"; if [ $$_e -ne 0 ]; then echo "$$_n: $${_d}s (FAILED)"; failed=1; else echo "$$_n: $${_d}s"; fi; done; [ $$failed -eq 0 ]; }; \
	pids=""; \
	( gate_run vet go vet ./... ) & pids="$$pids vet:$$!"; \
	( gate_run go-fix go fix -diff ./... ) & pids="$$pids go-fix:$$!"; \
	( gate_run mod-tidy go mod tidy -diff ) & pids="$$pids mod-tidy:$$!"; \
	( gate_run shellcheck shellcheck --norc -S style --enable=check-extra-masked-returns,check-set-e-suppressed,avoid-nullary-conditions,deprecate-which,quote-safe-variables,add-default-case internal/remote/*.sh scripts/rvm-git-safe.sh ) & pids="$$pids shellcheck:$$!"; \
	( gate_run workflow-shell env PYTHONWARNINGS=error python3 scripts/check_workflow_shell.py ) & pids="$$pids workflow-shell:$$!"; \
	( gate_run shellcheck-unassigned shellcheck --norc -S style --enable=check-unassigned-uppercase,require-double-brackets scripts/rvm-git-safe.sh ) & pids="$$pids shellcheck-unassigned:$$!"; \
	( gate_run py-compile env PYTHONWARNINGS=error python3 -m py_compile scripts/*.py internal/remote/*.py ) & pids="$$pids py-compile:$$!"; \
	gate_wait "$$pids" || exit 1; \
	$(MAKE) test || exit 1; \
	pids=""; clver=$$(sed -n 's/^## \([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$$/\1/p' CHANGELOG.md | head -n 1); \
	( gate_run test-collection env PYTHONWARNINGS=error python3 scripts/check_test_collection.py ) & pids="$$pids test-collection:$$!"; \
	( gate_run test-collection-test env PYTHONWARNINGS=error python3 scripts/check_test_collection_test.py ) & pids="$$pids test-collection-test:$$!"; \
	( gate_run sbom-lf env PYTHONWARNINGS=error python3 scripts/make_sbom_lf_test.py ) & pids="$$pids sbom-lf:$$!"; \
	( gate_run makefile-pins env PYTHONWARNINGS=error python3 scripts/makefile_pins_test.py ) & pids="$$pids makefile-pins:$$!"; \
	( gate_run changelog env PYTHONWARNINGS=error python3 scripts/check_changelog.py "$$clver" ) & pids="$$pids changelog:$$!"; \
	gate_wait "$$pids" || exit 1; \
	echo "check total: $$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - check_start ))s (measured monotonic clock, first step to last, including the test re-invocation)"

# cross reproduces the ci.yml cross job locally: vet, fix-diff and build every release
# target plus windows/amd64 compilation, without running foreign binaries.
# `make check` alone vets only the host GOOS, so a darwin-only break would
# otherwise surface only after push (or at release time). Each target prints
# its wall time so a slow GOOS is visible in the log, not just in the job total.
# Targets run concurrently, each building to its own scratch binary (never one
# shared output path); a failed target dumps its buffered log at its own line.
# The build carries the release LDFLAGS (-s -w -X main.version) like `release`
# does, so cross compiles the exact shipped link (a -ldflags parse error or a
# stripped-symbol issue surfaces here, not only at tag time); VERSION=dev stays.
cross:
	@mkdir -p $(SCRATCH); gd=$(SCRATCH)/.cross.$$$$; mkdir -p "$$gd"; trap 'rm -rf "$$gd"' EXIT; \
	pids=""; \
	for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do \
	  n=$$(printf '%s' "$$p" | tr '/' '_'); \
	  ( _s=$$(python3 -c 'import time; print(int(time.monotonic()))'); \
	    CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go vet ./... >"$$gd/$$n.out" 2>&1 && \
	    CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go fix -diff ./... >>"$$gd/$$n.out" 2>&1 && \
	    CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -buildvcs=false -buildmode=pie -ldflags '$(LDFLAGS)' -o "$$gd/bin.$$n" ./cmd/rvm-gauntlet >>"$$gd/$$n.out" 2>&1; \
	    _e=$$?; echo "$$(( $$(python3 -c 'import time; print(int(time.monotonic()))') - _s )) $$_e" >"$$gd/$$n.res" ) & \
	  pids="$$pids $$n:$$!"; \
	done; \
	failed=0; \
	for spec in $$pids; do _n=$${spec%%:*}; _p=$${spec##*:}; wait $$_p; read _d _e <"$$gd/$$_n.res"; if [ $$_e -ne 0 ]; then cat "$$gd/$$_n.out"; echo "cross $$_n: $${_d}s (FAILED)"; failed=1; else echo "cross $$_n: $${_d}s"; fi; done; \
	[ $$failed -eq 0 ]

# dist/: one binary per platform plus checksums.txt, named as update expects.
# Checksums must be reproducible on macOS too: sha256sum is GNU coreutils, absent on stock
# macOS/BSD, where shasum -a 256 is the equivalent. Either way the file is "<hex>  <name>"
# lines, which `update` parses by name.
# The glob is sorted explicitly with LC_ALL=C on the sort itself (not just the
# recipe's exported LC_ALL, which a command-line override could redo): checksum
# order must not depend on shell locale or filesystem enumeration order.
# The license-file globs below get the same LC_ALL=C sort (via `printf|LC_ALL=C sort`):
# a bare glob orders by the recipe-shell locale (a command-line LC_ALL override
# reaches it) and picks the first match, so two releases of the same tag could
# embed different license texts — sorted candidates make the pick
# locale-independent, matching make-sbom.py's sorted listdir.
# release runs the race suite explicitly (`release` recipe below, first line):
# `check` no longer runs it per-push, but a release must still fail on a race.
release: check
	$(MAKE) race
	rm -rf dist && mkdir -p dist
	for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -buildvcs=false -buildmode=pie -ldflags '$(LDFLAGS)' \
	    -o dist/rvm-gauntlet_$(VERSION)_$${p%/*}_$${p#*/} ./cmd/rvm-gauntlet || exit 1; \
	done
	cp LICENSE dist/LICENSE
	{ echo "Third-party licenses for modules compiled into rvm-gauntlet."; \
	  echo "Each module is under its own license below; this project is under"; \
	  echo "the license in the accompanying asset LICENSE (GNU AGPL v3)."; echo; } > dist/THIRD-PARTY-LICENSES.txt; \
	{ for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  GOOS=$${p%/*} GOARCH=$${p#*/} go list -deps -f '{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}' ./cmd/rvm-gauntlet || exit 1; \
	done; } > dist/.gomodules.txt || exit 1; \
	LC_ALL=C sort -u dist/.gomodules.txt > dist/.gomodules.sorted.txt || exit 1; \
	while IFS='|' read -r mod ver dir; do \
	  [ "$$mod" = "github.com/maci0/rvm-gauntlet" ] && continue; \
	  [ -n "$$mod" ] || continue; \
	  echo "=== $$mod $$ver ==="; \
	  found=; \
	  for f in $$(printf '%s\n' "$$dir"/LICENSE* "$$dir"/LICENCE* "$$dir"/COPYING* | LC_ALL=C sort); do \
	    [ -f "$$f" ] || continue; \
	    case "$$f" in *license_test.go) continue;; esac; \
	    cat "$$f" || exit 1; echo; found=1; break; \
	  done; \
	  [ -n "$$found" ] || { echo "make release: no license file in $$mod $$ver ($$dir)" >&2; exit 1; }; \
	  echo; \
	done < dist/.gomodules.sorted.txt >> dist/THIRD-PARTY-LICENSES.txt; ec=$$?; \
	rm -f dist/.gomodules.txt dist/.gomodules.sorted.txt; \
	[ $$ec -eq 0 ] || exit $$ec
	@command -v python3 >/dev/null || { echo "make release: python3 not found on PATH; install it (apt install python3, or brew install python3) and re-run" >&2; exit 1; }
	@python3 -c 'import sys; sys.exit(0 if sys.version_info >= (3, 10) else 1)' || { echo "make release: python3 is older than 3.10 (scripts/make-sbom.py requires 3.10+; see CONTRIBUTING.md Prerequisites); install a newer python3 and re-run" >&2; exit 1; }
	PYTHONWARNINGS=error python3 scripts/make-sbom.py dist/rvm-gauntlet_$(VERSION).cdx.json $(VERSION)
	cd dist && if command -v sha256sum >/dev/null; then sha256sum $$(printf '%s\n' LICENSE THIRD-PARTY-LICENSES.txt rvm-gauntlet_* | LC_ALL=C sort) > checksums.txt; else shasum -a 256 $$(printf '%s\n' LICENSE THIRD-PARTY-LICENSES.txt rvm-gauntlet_* | LC_ALL=C sort) > checksums.txt; fi
