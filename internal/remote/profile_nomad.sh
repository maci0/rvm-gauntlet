#!/usr/bin/env bash
# nomad launch profile: runs a HashiCorp Nomad client that joins existing servers.
# Run as `bash profile_nomad.sh [ARGS...]` with cwd = the session dir ~/.sortie/<id>; ARGS are
# appended to `nomad agent`. Runs as the login user with passwordless `sudo -n`, or as root;
# the client itself runs as root, which most task drivers need.
#
# No TLS is configured, so client-server RPC is unencrypted and unauthenticated: reach the
# servers only over a private network such as a tailnet. The client's HTTP API, which has no ACLs
# here, binds and advertises 127.0.0.1 only (Nomad refuses a loopback bind without the advertise).
#
# Env (the session's env file):
#   NOMAD_SERVERS            required  comma list of host:port
#   NOMAD_DATACENTER         optional  datacenter
#   NOMAD_NODE_CLASS         optional  client.node_class
#   NOMAD_NETWORK_INTERFACE  optional  client.network_interface
#   NODE_NAME                optional  name
set -euo pipefail

# NOMAD_SHA256 is the linux_amd64 line of
# https://releases.hashicorp.com/nomad/2.1.1/nomad_2.1.1_SHA256SUMS, whose .sig verified
# against HashiCorp's key C874 011F 0AB4 0511 0D02 1055 3436 5D94 72D7 468F
# (https://www.hashicorp.com/.well-known/pgp-key.txt).
NOMAD_VERSION=2.1.1
NOMAD_SHA256=073084f7690fdaea756ff1eff8b669b25c3a6c17778f19ae0c47606973ed3f39
NOMAD_ZIP_URL="https://releases.hashicorp.com/nomad/$NOMAD_VERSION/nomad_${NOMAD_VERSION}_linux_amd64.zip"

if [ -z "${NOMAD_SERVERS:-}" ]; then
  echo "nomad profile: set NOMAD_SERVERS in the env file" >&2
  exit 2
fi
# Values are spliced into HCL strings: allow only characters an address or name needs, so
# none can close the string or start an ${...} interpolation.
check() {
  case $2 in
    *[!$3]*) echo "nomad profile: $1 has a character outside [$3]: $2" >&2; exit 2 ;;
    *) ;;
  esac
}
check NOMAD_SERVERS "$NOMAD_SERVERS" '0-9A-Za-z.:,_-'
check NOMAD_DATACENTER "${NOMAD_DATACENTER:-}" '0-9A-Za-z._-'
check NOMAD_NODE_CLASS "${NOMAD_NODE_CLASS:-}" '0-9A-Za-z._-'
check NOMAD_NETWORK_INTERFACE "${NOMAD_NETWORK_INTERFACE:-}" '0-9A-Za-z._-'
check NODE_NAME "${NODE_NAME:-}" '0-9A-Za-z._-'
servers=
IFS=, read -ra list <<<"$NOMAD_SERVERS"
for s in "${list[@]}"; do [ -z "$s" ] || servers+="${servers:+, }\"$s\""; done
if [ -z "$servers" ]; then
  echo "nomad profile: set NOMAD_SERVERS in the env file" >&2
  exit 2
fi

host_platform=$(uname -sm)
case "$host_platform" in
  "Linux x86_64") ;;
  *) echo "nomad profile: this machine is $host_platform; only Linux x86_64 is supported" >&2; exit 1 ;;
esac
for t in curl sha256sum; do
  command -v "$t" >/dev/null || { echo "nomad profile: missing on this machine: $t" >&2; exit 1; }
done

uid=$(id -u)
as_root() { if [ "$uid" -eq 0 ]; then "$@"; else sudo -n "$@"; fi; }

D=$PWD
dir=$HOME/.sortie/nomad/$NOMAD_VERSION
if [ ! -x "$dir/nomad" ]; then
  if ! command -v unzip >/dev/null; then
    echo "nomad profile: unzip is missing; installing it with apt-get"
    as_root apt-get -qq update
    as_root apt-get -qq install -y unzip
  fi
  mkdir -p "$HOME/.sortie/nomad"
  # Per-process temp beside the destination; mv -T refuses a non-empty target, so the
  # first racing rerun to rename wins and the others drop their copy.
  tmp=$(mktemp -d "$HOME/.sortie/nomad/.install-XXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 300 -o "$tmp/nomad.zip" "$NOMAD_ZIP_URL"
  echo "$NOMAD_SHA256  $tmp/nomad.zip" | sha256sum -c -
  unzip -q "$tmp/nomad.zip" nomad -d "$tmp"
  rm "$tmp/nomad.zip"
  chmod 755 "$tmp/nomad"
  mv -T "$tmp" "$dir" 2>/dev/null || [ -x "$dir/nomad" ] || { echo "nomad profile: failed to install nomad into $dir" >&2; exit 1; }
  rm -rf "$tmp"
  trap - EXIT
fi

# The agent always runs as root, so its state lives outside $HOME.
data_dir=/var/lib/sortie-nomad/${D##*/}
{
  echo "data_dir = \"$data_dir\""
  [ -z "${NOMAD_DATACENTER:-}" ] || echo "datacenter = \"$NOMAD_DATACENTER\""
  [ -z "${NODE_NAME:-}" ] || echo "name = \"$NODE_NAME\""
  echo "client {"
  echo "  enabled = true"
  echo "  servers = [$servers]"
  [ -z "${NOMAD_NODE_CLASS:-}" ] || echo "  node_class = \"$NOMAD_NODE_CLASS\""
  [ -z "${NOMAD_NETWORK_INTERFACE:-}" ] || echo "  network_interface = \"$NOMAD_NETWORK_INTERFACE\""
  echo "}"
  printf 'addresses {\n  http = "127.0.0.1"\n}\nadvertise {\n  http = "127.0.0.1"\n}\n'
} >"$D/nomad-client.hcl.tmp"
mv -f "$D/nomad-client.hcl.tmp" "$D/nomad-client.hcl"
as_root mkdir -p "$data_dir"

echo "nomad profile: starting nomad $NOMAD_VERSION client for $NOMAD_SERVERS"
if [ "$uid" -eq 0 ]; then
  exec "$dir/nomad" agent -config="$D/nomad-client.hcl" "$@"
fi
exec sudo -n "$dir/nomad" agent -config="$D/nomad-client.hcl" "$@"
