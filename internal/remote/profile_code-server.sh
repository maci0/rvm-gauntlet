#!/usr/bin/env bash
set -euo pipefail
port=${CODE_SERVER_PORT:-8080}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 || $# )); then
  echo "code-server profile: no arguments expected; set CODE_SERVER_PORT to 1-65535" >&2
  exit 2
fi
if [[ -z ${PASSWORD:-} ]]; then
  echo "code-server profile: set PASSWORD in the env file" >&2
  exit 2
fi
command -v code-server >/dev/null || { echo "code-server profile: missing on this machine: code-server" >&2; exit 1; }
umask 077
unset HASHED_PASSWORD
exec code-server --config /dev/null --auth password --bind-addr "127.0.0.1:$port" \
  --disable-telemetry --disable-update-check --user-data-dir "$PWD/code-server-data" .
