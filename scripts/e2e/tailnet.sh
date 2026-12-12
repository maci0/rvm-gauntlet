#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname -- "${BASH_SOURCE[0]}")/../.."

# Keep tsnet's integration-only dependencies outside the shipping module.
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cp go.mod go.sum "$tmp/"
go test -modfile="$tmp/go.mod" -mod=mod -timeout=90s -count=1 ./scripts/e2e/testdata/tailnet
