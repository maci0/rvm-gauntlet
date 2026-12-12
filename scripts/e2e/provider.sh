#!/usr/bin/env bash
set -euo pipefail
export SORTIE_PROVIDER_E2E=1
exec "$(dirname -- "${BASH_SOURCE[0]}")/ssh.sh" -run '^TestLocalProvider$' "$@"
