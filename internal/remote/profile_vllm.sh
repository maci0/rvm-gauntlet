#!/usr/bin/env bash
set -euo pipefail
port=${VLLM_PORT:-8000}
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 || $# )); then
  echo "vllm profile: no arguments expected; set VLLM_PORT to 1-65535" >&2
  exit 2
fi
if [[ -z ${VLLM_MODEL:-} || $VLLM_MODEL == -* ]]; then
  echo "vllm profile: set VLLM_MODEL to a model ID or path in the env file" >&2
  exit 2
fi
command -v vllm >/dev/null || { echo "vllm profile: missing on this machine: vllm" >&2; exit 1; }
export VLLM_HOST_IP=127.0.0.1 VLLM_LOOPBACK_IP=127.0.0.1 VLLM_NO_USAGE_STATS=1
exec vllm serve "$VLLM_MODEL" --host 127.0.0.1 --port "$port"
