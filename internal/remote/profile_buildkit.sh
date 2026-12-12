#!/usr/bin/env bash
set -euo pipefail

if (($# == 0)); then
  echo "usage: sortie run [OPTIONS] buildkit BUILDCTL_BUILD_FLAGS..." >&2
  exit 2
fi
if [[ "$PWD" == *:* ]]; then
  echo "buildkit profile: workspace path cannot contain a colon" >&2
  exit 2
fi

docker_local=(env -u DOCKER_CONTEXT docker --host unix:///var/run/docker.sock)
if ! "${docker_local[@]}" info >/dev/null 2>&1; then
  docker_local=(sudo -n "${docker_local[@]}")
  if ! "${docker_local[@]}" info >/dev/null 2>&1; then
    echo "buildkit profile: start Docker on the worker and grant access to its local socket" >&2
    exit 1
  fi
fi

"${docker_local[@]}" run --rm --privileged \
  --volume "$PWD:/workspace" --workdir /workspace \
  --entrypoint buildctl-daemonless.sh moby/buildkit:buildx-stable-1 build "$@"
