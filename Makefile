VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)
SCRATCH := $(CURDIR)/.scratch
PKG ?= ./...
RUN ?=

.PHONY: build check fmt help test test-one release

help:
	@echo "make build      build binary to .scratch/rvm-gauntlet"
	@echo "make fmt        gofmt -w cmd internal"
	@echo "make test       run all tests (TMPDIR under .scratch/)"
	@echo "make test-one   one package/test: make test-one PKG=./internal/ntfy RUN=TestWaitAddress"
	@echo "make check      full CI gate: gofmt, go vet, shellcheck, tests"
	@echo "make release    build dist/ binaries for VERSION (as CI does on a tag)"

build:
	mkdir -p $(SCRATCH)
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(SCRATCH)/rvm-gauntlet ./cmd/rvm-gauntlet

fmt:
	gofmt -w cmd internal

# test runs go test -v into $(SCRATCH)/test-output.txt (CI keeps it as an artifact), prints
# the output, then the slowest tests and any skips, and exits with go test's status. -v is
# what makes per-test times visible at all; a bare go test prints only per-package times.
test:
	mkdir -p $(SCRATCH)/tmp
	@TMPDIR=$(SCRATCH)/tmp go test -v ./... > $(SCRATCH)/test-output.txt 2>&1; ec=$$?; \
	cat $(SCRATCH)/test-output.txt; \
	echo "--- slowest tests ---"; \
	grep -E '^--- (PASS|FAIL|SKIP)' $(SCRATCH)/test-output.txt | sed 's/.*(\([0-9.]*\)s)/\1 &/' | sort -nr | head -n 10 | cut -d' ' -f2-; \
	echo "--- skips ---"; \
	grep -E '^--- SKIP|no test files' $(SCRATCH)/test-output.txt || echo "(no skips)"; \
	exit $$ec

test-one:
	mkdir -p $(SCRATCH)/tmp
	TMPDIR=$(SCRATCH)/tmp go test $(PKG) -run '$(RUN)' -v

# check runs the cheap checks first (gofmt, vet, shellcheck), then the tests, so a
# formatting or lint failure stops the gate in seconds instead of after the test run.
# gofmt is scoped to cmd/ and internal/: `gofmt -l .` also lists generated files make test
# leaves under .scratch/tmp/, so a second `make check` fails on a clean tree.
check:
	test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	go vet ./...
	@command -v shellcheck >/dev/null || { echo "make check: shellcheck not found on PATH; install it (apt install shellcheck, or brew install shellcheck) and re-run" >&2; exit 1; }
	shellcheck internal/remote/*.sh
	$(MAKE) test

# dist/: one binary per platform plus checksums.txt, named as update expects
release: check
	rm -rf dist && mkdir -p dist
	for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -ldflags '$(LDFLAGS)' \
	    -o dist/rvm-gauntlet_$(VERSION)_$${p%/*}_$${p#*/} ./cmd/rvm-gauntlet || exit 1; \
	done
	cd dist && sha256sum rvm-gauntlet_* > checksums.txt
