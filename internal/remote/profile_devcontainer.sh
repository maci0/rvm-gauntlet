#!/usr/bin/env bash
set -euo pipefail

if (($#)); then
  echo "usage: sortie run [OPTIONS] devcontainer" >&2
  exit 2
fi
if [[ ! -f .devcontainer/devcontainer.json && ! -f .devcontainer.json ]]; then
  echo "devcontainer profile: set --workdir to a workspace with a Dev Container configuration" >&2
  exit 1
fi
if ! command -v devcontainer >/dev/null; then
  echo "devcontainer profile: install the Dev Container CLI on the worker's PATH" >&2
  exit 1
fi

unset DOCKER_CONTEXT
export DOCKER_HOST=unix:///var/run/docker.sock
if ! docker info >/dev/null 2>&1; then
  echo "devcontainer profile: start Docker and grant the SSH user access to its local socket" >&2
  exit 1
fi
devcontainer up --workspace-folder "$PWD"
