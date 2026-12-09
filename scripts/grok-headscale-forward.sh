#!/usr/bin/env bash
set -euo pipefail

if (($# != 2)); then
  echo 'usage: grok-headscale-forward.sh TAILCAT_BINARY ADDRESS_FILE' >&2
  exit 2
fi

read -r relay < "$2"
export TS_DEBUG_ALWAYS_USE_DERP=true
child=
stop() {
  if [[ -n $child ]]; then
    kill "$child" 2>/dev/null || true
    for _ in {1..5}; do
      kill -0 "$child" 2>/dev/null || break
      sleep 0.2
    done
    kill -KILL "$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
    child=
  fi
}
trap stop EXIT
trap 'exit 0' INT TERM

while true; do
  "$1" forward --key=new "$relay" 17080 &
  child=$!
  failures=0
  sleep 3
  while kill -0 "$child" 2>/dev/null; do
    if curl -fsS --max-time 4 http://127.0.0.1:17080/health >/dev/null 2>&1; then
      failures=0
    else
      failures=$((failures + 1))
      if ((failures >= 3)); then
        break
      fi
    fi
    sleep 5
  done
  stop
  sleep 2
done
