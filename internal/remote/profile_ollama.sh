#!/usr/bin/env bash
set -euo pipefail
port=${OLLAMA_PORT:-11434}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 || $# )); then
  echo "ollama profile: no arguments expected; set OLLAMA_PORT to 1-65535" >&2
  exit 2
fi
command -v ollama >/dev/null || { echo "ollama profile: missing on this machine: ollama" >&2; exit 1; }
export OLLAMA_HOST="127.0.0.1:$port" OLLAMA_NO_CLOUD=1
exec ollama serve
