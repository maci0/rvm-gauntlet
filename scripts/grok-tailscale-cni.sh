#!/usr/bin/env bash
set -euo pipefail

if (($# != 4)); then
  echo 'usage: grok-tailscale-cni.sh k3s|k0s POD_CIDR TAILSCALE_BINARY SOCKET' >&2
  exit 2
fi

case "$1" in
  k3s) cluster=10.42.0.0/16; prefix=10.42 ;;
  k0s) cluster=10.244.0.0/16; prefix=10.244 ;;
  *) exit 2 ;;
esac
cidr=$2
if [[ ! $cidr =~ ^(10\.[0-9]+)\.([0-9]{1,3})\.0/24$ ]] ||
  [[ ${BASH_REMATCH[1]} != "$prefix" ]] || ((10#${BASH_REMATCH[2]} > 255)); then
  echo 'expected a /24 allocated from the selected cluster pod CIDR' >&2
  exit 2
fi
gateway=${cidr%.*}.1
bridge=rvmcni0
tailnet=rvmts0
wan=$(ip -4 route show default | awk 'NR == 1 {print $5}')
test -n "$wan"
ip link show "$tailnet" >/dev/null
sysctl -qw net.ipv4.ip_forward=1

rule() {
  local binary=$1 table=$2 chain=$3
  shift 3
  "$binary" -w -t "$table" -C "$chain" "$@" 2>/dev/null ||
    "$binary" -w -t "$table" -I "$chain" 1 "$@"
}

forwarding_rules() {
  local binary=$1
  rule "$binary" filter FORWARD -i "$bridge" -o "$bridge" -s "$cidr" -d "$cidr" -j ACCEPT
  rule "$binary" filter FORWARD -i "$bridge" -o "$tailnet" -s "$cidr" -j ACCEPT
  rule "$binary" filter FORWARD -i "$tailnet" -o "$bridge" -d "$cidr" -j ACCEPT
  rule "$binary" filter FORWARD -i "$tailnet" -o "$tailnet" -s 100.103.44.0/24 -d "$cluster" -m conntrack --ctstate DNAT -j ACCEPT
  rule "$binary" filter FORWARD -i "$tailnet" -o "$tailnet" -s "$cluster" -d 100.103.44.0/24 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
  rule "$binary" filter FORWARD -i "$bridge" -o "$wan" -s "$cidr" -j ACCEPT
  rule "$binary" filter FORWARD -i "$wan" -o "$bridge" -d "$cidr" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
}

forwarding_rules iptables
# The VM image's Docker firewall can also drop forwarding in legacy iptables.
if iptables-legacy -S FORWARD 2>/dev/null | grep '^-P FORWARD DROP' >/dev/null; then
  forwarding_rules iptables-legacy
fi
rule iptables nat POSTROUTING -s "$cidr" ! -d "$cluster" -o "$wan" -j MASQUERADE

install -d /etc/cni/net.d
config=$(mktemp /etc/cni/net.d/.rvm-tailscale.XXXXXXXX)
trap 'test ! -e "$config" || unlink "$config"' EXIT
cat > "$config" <<EOF
{
  "cniVersion": "1.0.0",
  "name": "rvm-tailscale",
  "plugins": [
    {"type": "bridge", "bridge": "$bridge", "isGateway": true, "mtu": 1280,
     "ipam": {"type": "host-local", "ranges": [[{"subnet": "$cidr", "gateway": "$gateway"}]],
              "routes": [{"dst": "0.0.0.0/0"}]}},
    {"type": "portmap", "capabilities": {"portMappings": true}}
  ]
}
EOF
chmod 644 "$config"
mv -f -- "$config" /etc/cni/net.d/10-rvm-tailscale.conflist
"$3" --socket="$4" set --advertise-routes="$cidr"
