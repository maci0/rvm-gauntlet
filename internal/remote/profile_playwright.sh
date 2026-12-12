#!/usr/bin/env bash
set -euo pipefail
port=${PLAYWRIGHT_PORT:-3000}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 || $# )); then
  echo "playwright profile: no arguments expected; set PLAYWRIGHT_PORT to 1-65535" >&2
  exit 2
fi
command -v playwright >/dev/null || { echo "playwright profile: missing on this machine: playwright" >&2; exit 1; }
exec playwright run-server --host 127.0.0.1 --port "$port"
