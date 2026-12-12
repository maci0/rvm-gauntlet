#!/usr/bin/env bash
set -euo pipefail
port=${JUPYTER_PORT:-8888}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 || $# )); then
  echo "jupyter profile: no arguments expected; set JUPYTER_PORT to 1-65535" >&2
  exit 2
fi
if [[ -z ${JUPYTER_TOKEN:-} ]]; then
  echo "jupyter profile: set JUPYTER_TOKEN in the env file" >&2
  exit 2
fi
command -v jupyter-lab >/dev/null || { echo "jupyter profile: missing on this machine: jupyter-lab" >&2; exit 1; }
umask 077
export JUPYTER_NO_CONFIG=1
exec jupyter-lab --ip=127.0.0.1 --port="$port" --ServerApp.port_retries=0 \
  --no-browser --ServerApp.root_dir="$PWD" --ServerApp.log_level=ERROR
