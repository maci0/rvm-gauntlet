#!/usr/bin/env bash
set -euo pipefail

if (($# != 3)); then
  echo 'usage: grok-approve-pod-route.sh HEADSCALE_CONTAINER KUBECONFIG NODE' >&2
  exit 2
fi

container=$1
kubeconfig=$2
node=$3
# Tools before any read: an empty route record from a missing docker would
# otherwise fail inside jq and read as "no such node".
for t in kubectl jq docker; do
  command -v "$t" >/dev/null 2>&1 || { echo "missing on this host: $t" >&2; exit 1; }
done
record=$(kubectl --kubeconfig="$kubeconfig" get node "$node" -o json)
cidr=$(jq -er '
  .spec.podCIDR
  | select(test("^10\\.244\\.[0-9]{1,3}\\.0/24$"))
  | select((split(".")[2] | tonumber) <= 255)' <<< "$record")
address=$(jq -er '
  [.status.addresses[] | select(.type == "InternalIP" and (.address | startswith("100.103.44."))) | .address]
  | select(length == 1) | .[0]' <<< "$record")

# Match the node address as well as its name. A replacement may reuse a name.
route=$(docker exec "$container" headscale nodes list-routes -o json |
  jq -cer --arg node "$node" --arg address "$address" --arg cidr "$cidr" '
    map(select(.given_name == $node and (.ip_addresses | index($address))))
    | select(length == 1) | .[0]
    | select(.available_routes | index($cidr))
    | {id, approved: (.approved_routes // [])}')
approved=$(jq -c '.approved' <<< "$route")
if [[ $approved == "[\"$cidr\"]" ]]; then
  printf '%s already serves %s\n' "$node" "$cidr"
elif [[ $approved == '[]' ]]; then
  id=$(jq -er '.id' <<< "$route")
  docker exec "$container" headscale nodes approve-routes --identifier "$id" --routes "$cidr"
else
  echo "$node has other approved routes. Review the Headscale node before changing them." >&2
  exit 1
fi
