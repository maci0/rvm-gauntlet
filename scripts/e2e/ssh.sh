#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname -- "${BASH_SOURCE[0]}")/../.."

export SORTIE_SSH_E2E=1
export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly
exec go test -count=1 -timeout=4m -v ./scripts/e2e "$@"
