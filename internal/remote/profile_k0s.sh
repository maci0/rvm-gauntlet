#!/usr/bin/env bash
# k0s worker profile: joins this machine to an existing k0s controller as a worker and runs
# `k0s worker` in the foreground. Run as `bash profile_k0s.sh [ARGS...]` with cwd = the session
# dir; ARGS (what the user put after `--`) go to `k0s worker` unchanged. Safe to re-run.
#
# Env (exported from the session's env file):
#   K0S_TOKEN    required  worker join token (`k0s token create --role=worker` on the controller).
#                          Written mode 600 to ./k0s-token and passed with --token-file, never argv.
#   NODE_IP      optional  kubelet --node-ip (comma-separated for dual stack)
#   NODE_NAME    optional  kubelet --hostname-override (lowercase DNS name)
#   NODE_LABELS  optional  k0s worker --labels, key=value,...
#   NODE_TAINTS  optional  k0s worker --taints, key=value:effect,...
#
# The controller must be reachable from this machine; the worker uses whatever CNI the cluster
# ships. Observed on Grok VMs (2026-12-09): kube-router, the default k0s CNI, failed because the
# VM kernel lacks ipset support, and two Grok VMs had no direct UDP path to each other.
# Data and kubelet root dirs are separate from a default k0s install on the same host.
set -euo pipefail

# Inputs first: a missing or malformed value exits 2 before any side effect. Builtins only.
if [ -z "${K0S_TOKEN:-}" ]; then
  echo "k0s profile: set K0S_TOKEN in the env file" >&2
  exit 2
fi
# NODE_IP and NODE_NAME are joined into the single --kubelet-extra-args string, which k0s
# splits on spaces: anything but address or DNS-name characters would add kubelet flags.
if [ -n "${NODE_IP:-}" ] && ! [[ $NODE_IP =~ ^[0-9A-Fa-f.:,]+$ ]]; then
  echo "k0s profile: NODE_IP must be an IP address (comma-separated for dual stack)" >&2
  exit 2
fi
if [ -n "${NODE_NAME:-}" ] && ! [[ $NODE_NAME =~ ^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$ ]]; then
  echo "k0s profile: NODE_NAME must be a lowercase DNS name" >&2
  exit 2
fi

K0S_VERSION=v1.37.3+k0s.0
# SHA-256 of k0s-v1.37.3+k0s.0-amd64, from the release's sha256sums.txt
# (https://github.com/k0sproject/k0s/releases/download/v1.37.3%2Bk0s.0/sha256sums.txt),
# equal to GitHub's asset digest for the same file.
K0S_SHA256=1104c14987757196b9b7966714aa10bed9a6608cdb5b7f8313d5a9ae709c6840
K0S_URL=https://github.com/k0sproject/k0s/releases/download/v1.37.3%2Bk0s.0/k0s-v1.37.3+k0s.0-amd64
K0S_DATA_DIR=/var/lib/k0s-sortie
K0S_KUBELET_ROOT=/var/lib/kubelet-sortie-k0s
D=$PWD

host_platform=$(uname -sm)
case "$host_platform" in
  "Linux x86_64") ;;
  *) echo "k0s profile: this machine is $host_platform; only Linux x86_64 is supported" >&2; exit 1 ;;
esac
for t in curl sha256sum flock; do
  command -v "$t" >/dev/null || { echo "k0s profile: missing on this machine: $t" >&2; exit 1; }
done
uid=$(id -u)
if [ "$uid" -ne 0 ] && ! sudo -n true 2>/dev/null; then
  echo "k0s profile: needs root or passwordless sudo (sudo -n)" >&2
  exit 1
fi

# Shared across sessions: download to a per-process temp dir beside the destination, verify,
# then rename into place. mv -T refuses to nest inside a dir a racing rerun already published.
k0s_dir=$HOME/.sortie/k0s/$K0S_VERSION
if [ ! -x "$k0s_dir/k0s" ]; then
  mkdir -p "$HOME/.sortie/k0s"
  k0s_tmp=$(mktemp -d "$HOME/.sortie/k0s/.install-XXXXXX")
  trap 'rm -rf "$k0s_tmp"' EXIT
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 900 -o "$k0s_tmp/k0s" "$K0S_URL"
  echo "$K0S_SHA256  $k0s_tmp/k0s" | sha256sum -c -
  chmod 755 "$k0s_tmp/k0s"
  mv -T "$k0s_tmp" "$k0s_dir" 2>/dev/null || [ -x "$k0s_dir/k0s" ] ||
    { echo "k0s profile: failed to install k0s $K0S_VERSION into $k0s_dir" >&2; exit 1; }
  rm -rf "$k0s_tmp"
  trap - EXIT
fi

# mktemp creates the file mode 600; the rename replaces any older token file whole.
token_tmp=$(mktemp "$D/k0s-token-XXXXXX")
printf '%s\n' "$K0S_TOKEN" >"$token_tmp"
mv -f "$token_tmp" "$D/k0s-token"
unset K0S_TOKEN

args=(-n -F /run/lock/sortie-k0s-worker.lock "$k0s_dir/k0s" worker "--token-file=$D/k0s-token" "--data-dir=$K0S_DATA_DIR" "--kubelet-root-dir=$K0S_KUBELET_ROOT")
kubelet_args=()
if [ -n "${NODE_IP:-}" ]; then kubelet_args+=("--node-ip=$NODE_IP"); fi
if [ -n "${NODE_NAME:-}" ]; then kubelet_args+=("--hostname-override=$NODE_NAME"); fi
if [ "${#kubelet_args[@]}" -gt 0 ]; then args+=("--kubelet-extra-args=${kubelet_args[*]}"); fi
if [ -n "${NODE_LABELS:-}" ]; then args+=("--labels=$NODE_LABELS"); fi
if [ -n "${NODE_TAINTS:-}" ]; then args+=("--taints=$NODE_TAINTS"); fi

# as_root, with exec: a shell function cannot be exec'd, so the root test is inline.
if [ "$uid" -eq 0 ]; then
  exec flock "${args[@]}" "$@"
fi
exec sudo -n flock "${args[@]}" "$@"
