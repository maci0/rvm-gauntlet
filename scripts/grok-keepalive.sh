#!/usr/bin/env bash
set -u

if (($# == 0)); then
  echo 'usage: grok-keepalive.sh SESSION_ID [SESSION_ID...]
SORTIE_KEEPALIVE_SECONDS sets the interval (default: 600)' >&2
  exit 2
fi

for id in "$@"; do
  if [[ ! $id =~ ^[0-9]{8}-[0-9]{6}$ ]]; then
    echo "invalid session ID: $id" >&2
    exit 2
  fi
done

interval=${SORTIE_KEEPALIVE_SECONDS:-600}
if [[ ! $interval =~ ^[1-9][0-9]{0,8}$ ]]; then
  echo 'SORTIE_KEEPALIVE_SECONDS must be a positive integer' >&2
  exit 2
fi

while true; do
  for id in "$@"; do
    "${SORTIE_KEEPALIVE_BIN:-sortie}" status "$id" || true
  done
  sleep "$interval"
done
