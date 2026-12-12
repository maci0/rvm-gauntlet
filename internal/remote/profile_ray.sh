#!/usr/bin/env bash
set -euo pipefail
if (( $# == 0 )) || [[ $1 != *.py || ! -f $1 || ! -r $1 ]]; then
  echo "ray profile: expected a readable Python script followed by its arguments" >&2
  exit 2
fi
for tool in unshare setpriv ip python3; do
  command -v "$tool" >/dev/null || { echo "ray profile: missing on this machine: $tool" >&2; exit 1; }
done
# Ray opens internal listeners beyond its head port. Keep them off the worker network.
exec unshare --user --map-current-user --net --pid --fork --kill-child --mount-proc --keep-caps \
  bash -ec 'ip link set lo up; export RAY_ADDRESS=local RAY_USAGE_STATS_ENABLED=0; exec setpriv --ambient-caps=-all --inh-caps=-all --bounding-set=-all python3 -- "$@"' "$0" "$@"
