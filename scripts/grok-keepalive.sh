#!/usr/bin/env bash
set -u

if (($# == 0)); then
  echo 'usage: grok-keepalive.sh SESSION_ID [SESSION_ID...]' >&2
  exit 2
fi

for id in "$@"; do
  if [[ ! $id =~ ^[0-9]{8}-[0-9]{6}$ ]]; then
    echo "invalid session ID: $id" >&2
    exit 2
  fi
done

while true; do
  for id in "$@"; do
    "${RVM_KEEPALIVE_BIN:-rvm-gauntlet}" status "$id" || true
  done
  sleep 30
done
