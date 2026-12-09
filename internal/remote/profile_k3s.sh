#!/usr/bin/env bash
# k3s launch profile: joins this machine to an existing, reachable K3s server as an agent.
# Run as `bash profile_k3s.sh [ARGS...]` with cwd = the session dir ~/.sortie/<id>; ARGS are
# appended to `k3s agent`. Runs as the login user with passwordless `sudo -n`, or as root.
#
# Env (the session's env file):
#   K3S_URL      required  server URL, e.g. https://10.0.0.1:6443
#   K3S_TOKEN    required  join token; written mode 600 under the session dir, passed by
#                          --token-file, never on argv
#   NODE_IP      optional  --node-ip
#   NODE_NAME    optional  --node-name
#   NODE_LABELS  optional  comma list, one --node-label each (key=value)
#   NODE_TAINTS  optional  comma list, one --node-taint each (key=value:Effect)
set -euo pipefail

# K3S_SHA256 is the "k3s" line of the release's sha256sum-amd64.txt:
# https://github.com/k3s-io/k3s/releases/download/v1.37.3%2Bk3s1/sha256sum-amd64.txt
K3S_VERSION=v1.37.3+k3s1
K3S_SHA256=08ff1663d3e1aa392785c3d8928a33b296ccb6753037e00b490ce35a9810ec3c
K3S_BIN_URL="https://github.com/k3s-io/k3s/releases/download/${K3S_VERSION/+/%2B}/k3s"

for v in K3S_URL K3S_TOKEN; do
  if [ -z "${!v:-}" ]; then
    echo "k3s profile: set $v in the env file" >&2
    exit 2
  fi
done

host_platform=$(uname -sm)
case "$host_platform" in
  "Linux x86_64") ;;
  *) echo "k3s profile: this machine is $host_platform; only Linux x86_64 is supported" >&2; exit 1 ;;
esac
for t in curl sha256sum; do
  command -v "$t" >/dev/null || { echo "k3s profile: missing on this machine: $t" >&2; exit 1; }
done

D=$PWD
uid=$(id -u)
dir=$HOME/.sortie/k3s/$K3S_VERSION
if [ ! -x "$dir/k3s" ]; then
  mkdir -p "$HOME/.sortie/k3s"
  # Per-process temp beside the destination; mv -T refuses a non-empty target, so the
  # first racing rerun to rename wins and the others drop their copy.
  tmp=$(mktemp -d "$HOME/.sortie/k3s/.install-XXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 300 -o "$tmp/k3s" "$K3S_BIN_URL"
  echo "$K3S_SHA256  $tmp/k3s" | sha256sum -c -
  chmod 755 "$tmp/k3s"
  mv -T "$tmp" "$dir" 2>/dev/null || [ -x "$dir/k3s" ] || { echo "k3s profile: failed to install k3s into $dir" >&2; exit 1; }
  rm -rf "$tmp"
  trap - EXIT
fi

(umask 077 && printf '%s\n' "$K3S_TOKEN" >"$D/k3s.token")

args=(agent --server="$K3S_URL" --token-file="$D/k3s.token")
[ -z "${NODE_IP:-}" ] || args+=(--node-ip="$NODE_IP")
[ -z "${NODE_NAME:-}" ] || args+=(--node-name="$NODE_NAME")
IFS=, read -ra labels <<<"${NODE_LABELS:-}"
for l in "${labels[@]}"; do [ -z "$l" ] || args+=(--node-label="$l"); done
IFS=, read -ra taints <<<"${NODE_TAINTS:-}"
for t in "${taints[@]}"; do [ -z "$t" ] || args+=(--node-taint="$t"); done

echo "k3s profile: starting k3s $K3S_VERSION agent for $K3S_URL"
if [ "$uid" -eq 0 ]; then
  exec "$dir/k3s" "${args[@]}" "$@"
fi
exec sudo -n "$dir/k3s" "${args[@]}" "$@"
