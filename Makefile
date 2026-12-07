VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)
SCRATCH := $(CURDIR)/.scratch

.PHONY: build check test release

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(SCRATCH)/rvm-gauntlet ./cmd/rvm-gauntlet

test:
	mkdir -p $(SCRATCH)/tmp
	TMPDIR=$(SCRATCH)/tmp go test ./...

check: test
	test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go vet ./...
	shellcheck internal/remote/*.sh

# dist/: one binary per platform plus checksums.txt, named as update expects
release: check
	rm -rf dist && mkdir -p dist
	for p in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
	  CGO_ENABLED=0 GOOS=$${p%/*} GOARCH=$${p#*/} go build -trimpath -ldflags '$(LDFLAGS)' \
	    -o dist/rvm-gauntlet_$(VERSION)_$${p%/*}_$${p#*/} ./cmd/rvm-gauntlet || exit 1; \
	done
	cd dist && sha256sum rvm-gauntlet_* > checksums.txt
