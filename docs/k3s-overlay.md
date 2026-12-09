# K3s and k0s workers on Grok VMs

Both K3s and k0s ran cross-node workloads on two Grok workers. Use this setup for a Grok-only worker pool.

For the verified kernel Tailscale setup, see [Kubernetes over Tailscale on Grok VMs](grok-tailscale-kubernetes.md). This page records the earlier relay experiments.

## What the lab showed

| Finding | Consequence |
| --- | --- |
| Both Grok VMs had the native IP `172.30.0.2`. | Assign a unique overlay IP to each node. |
| A socat reachability probe got back the nonce of the VM that sent it. | The probe reached itself, not a peer. A cross-VM test must check a nonce unique to the remote VM. |
| Grok VMs can open `/dev/net/tun` under `sudo` and create a kernel WireGuard interface. | A TUN overlay and Flannel `wireguard-native` both worked. |
| VXLAN was unavailable. | Flannel's default backend fails. Use `wireguard-native` or a bridge CNI with static routes. |
| `tailscaled` v1.106.4 started its kernel interface and stopped at login. | Kernel Tailscale may be possible. No VM was enrolled in a tailnet, so this is untested. |

## Overlay used by both paths

A relay on the local host accepts one WebSocket per VM, authenticated with a per-node bearer token, and forwards IPv4 packets between Linux TUN devices on `10.254.73.0/24` (MTU 1350). The VMs reach it through a temporary Cloudflare quick tunnel. Overlay address `10.254.73.1` maps to the control plane API, which listens only on the local host's loopback. The Kubernetes API was never exposed directly.

Tailcat can replace the Cloudflare hop: VMs forward an encrypted TCP stream over Tailcat to the same authenticated relay. K3s cross-node pod HTTP passed over it too. Node ping was about 433 ms over Tailcat and 470 ms over Cloudflare, from small samples, so this is no evidence that either is faster. Keep Tailcat on DERP in the lab: no direct path was established, and a direct path routed through the overlay TUN would carry the overlay inside itself. Tailcat has no flag that forces DERP, so enforce it outside Tailcat.

## K3s path

```mermaid
flowchart LR
  classDef setup fill:#dbeafe,stroke:#3b82f6,color:#1e3a5f
  classDef migration fill:#fef9c3,stroke:#eab308,color:#713f12
  classDef success fill:#bbf7d0,stroke:#16a34a,color:#14532d

  subgraph local["Local host"]
    api["K3s server in Docker<br/>agentless, 127.0.0.1:16443"]
    relay["Packet relay<br/>bearer token per node<br/>10.254.73.1:6443 to API"]
  end
  cf["Cloudflare quick tunnel<br/>or Tailcat over DERP"]
  subgraph grok["Grok VMs"]
    w2["worker 10.254.73.2<br/>TUN + flannel wireguard-native"]
    w3["worker 10.254.73.3<br/>TUN + flannel wireguard-native"]
  end
  api --- relay
  relay <-->|WebSocket| cf
  cf <--> w2
  cf <--> w3
  w2 <-.->|pod traffic via relay| w3

  class api,relay setup
  class cf migration
  class w2,w3 success
```

- Server: K3s `v1.37.3+k3s1` with `--disable-agent --egress-selector-mode=cluster`, so it runs no kubelet or CNI and registers no node.
- Workers: `node-ip` set to the overlay address, Flannel backend `wireguard-native` over the TUN.
- Result: both workers `Ready`; HTTP between pods on different nodes passed.

## k0s path

```mermaid
flowchart LR
  classDef setup fill:#dbeafe,stroke:#3b82f6,color:#1e3a5f
  classDef success fill:#bbf7d0,stroke:#16a34a,color:#14532d

  subgraph local["Local host"]
    ctl["k0s controller in Docker<br/>API 26443, Konnectivity 28132<br/>network.provider: custom"]
    relay["Packet relay<br/>10.254.73.1"]
  end
  subgraph grok["Grok VMs"]
    w4["worker 10.254.73.4<br/>bridge CNI 10.244.0.0/24"]
    w5["worker 10.254.73.5<br/>bridge CNI 10.244.1.0/24"]
  end
  ctl --- relay
  relay <-->|"WebSocket, routes 10.244.x.0/24 to node"| w4
  relay <--> w5

  class ctl,relay setup
  class w4,w5 success
```

- Controller: separate Docker container so its ports do not collide with the K3s lab; `api.externalAddress: 10.254.73.1`.
- kube-router, the default k0s CNI, failed because the VM kernel lacks ipset support.
- Replacement: the CNI `bridge` and `host-local` plugins with one `/24` per node, explicit routes to the other nodes' pod CIDRs via the TUN, and `FORWARD` rules limited to the overlay and pod ranges.
- Cross-node pod HTTP passed. Same-node pod ICMP and TCP failed on both workers, and cluster DNS failed from the tested pod. Bridge netfilter was enabled. The likely gap is `FORWARD` from the CNI bridge back to itself. A bridge-scoped rule and a DNS retest are needed before using this k0s configuration. Same-node traffic and DNS worked in K3s.

## Cross-node network benchmark

Two Grok workers per cluster. K3s used Tailcat over DERP for the relay transport. k0s used the Cloudflare quick tunnel. Each direction had ten pings and five separate 4 MiB HTTP downloads, with no packet loss in the ping samples. Mean throughput averages the five per-transfer rates. The clusters used different VM pairs, transports, and CNIs, so the measurements compare the complete lab paths.

| Cluster | Network | Worker source → destination | Mean RTT (ms) | Download times (s) | Mean time (s) | Mean Mbps |
| --- | --- | --- | ---: | --- | ---: | ---: |
| k3s | pod | 3 → 2 | 434.7 | 13.74 / 8.57 / 12.23 / 13.48 / 11.30 | 11.86 | 2.91 |
| k3s | pod | 2 → 3 | 434.0 | 12.40 / 19.46 / 22.73 / 18.33 / 12.88 | 17.16 | 2.07 |
| k3s | host | 3 → 2 | 441.7 | 9.95 / 8.44 / 9.23 / 12.07 / 23.46 | 12.63 | 3.04 |
| k3s | host | 2 → 3 | 438.5 | 12.13 / 11.89 / 12.26 / 12.07 / 12.89 | 12.25 | 2.74 |
| k0s | pod | 5 → 4 | 469.9 | 11.20 / 4.95 / 4.80 / 4.80 / 4.94 | 6.14 | 6.11 |
| k0s | pod | 4 → 5 | 469.3 | 4.78 / 4.75 / 4.75 / 4.74 / 9.24 | 5.65 | 6.37 |
| k0s | host | 5 → 4 | 469.7 | 4.76 / 4.76 / 4.97 / 4.75 / 4.77 | 4.80 | 6.99 |
| k0s | host | 4 → 5 | 469.5 | 4.75 / 9.14 / 4.75 / 4.75 / 4.75 | 5.63 | 6.39 |

From the controller host, mean overlay RTT was 217.0 and 216.8 ms to K3s workers, and 237.1 and 231.9 ms to k0s workers.

Worker-to-worker RTT matched the sum of the two host legs. Pod and node RTT were within 8 ms on both paths, so changing the CNI alone would leave most of the latency. Downloads used a single HTTP stream and measured short transfers, including TCP slow start.

## Faster Grok-to-Grok paths

A second pair of fresh Grok VMs reached public STUN servers, but each VM's UDP mapping varied by destination. Each sent 299 hole-punch probes and received zero from its peer. Kernel WireGuard interfaces came up without a handshake. Tailcat reached the peer through New York DERP at **16.0 ms mean RTT** (24 pings, 15.4 to 18.9 ms). No direct Tailcat path formed in 30 seconds.

Three 4 MiB HTTP transfers in each direction through `tailcat forward` took 1.54 s each, or **21.7 Mbps**. Tailcat's built-in throughput test declined the shared DERP, so the measurements used HTTP over the forwarded connection. These were VM-to-VM tests without Kubernetes in the path.

1. For Kubernetes, test one WireGuard hub in Ashburn first. Have both workers dial its public UDP endpoint and measure each leg. Put node IPs on WireGuard and route each pod CIDR to its worker without adding a second WireGuard tunnel. A Tailscale Peer Relay is another option if kernel-mode Tailscale can enroll both workers. Neither hub was tested. [WireGuard quick start](https://www.wireguard.com/quickstart/#nat-and-firewall-traversal-persistence) · [Tailscale Peer Relays](https://tailscale.com/docs/features/peer-relay)
2. If UDP to the hub fails, use a nearby authenticated TLS relay. Tailcat over public DERP already works for low-volume VM-to-VM traffic. Measure host and pod RTT and repeat bidirectional downloads on the same pair before selecting a Kubernetes transport.
3. Recheck direct UDP on new images or regions. Require a WireGuard handshake and cross-worker packets, or confirm `direct` with `tailscale ping` and `tailscale status`. Grok documents a userspace proxy for Tailscale. Confirm kernel networking separately for Kubernetes. [Tailscale diagnostics](https://tailscale.com/docs/reference/troubleshooting/poor-performance-tailnet) · [Grok VPN](https://docs.grok.com/build/agents-window/cloud-agent/vpn)

## Grok startup config

`start` installs packages. The terminal waits for a worker script that arrives later over SSH, so the join token and relay token never enter the environment, the prompt, or argv.

```json
{
  "start": "if sudo -n apt-get -qq update && sudo -n apt-get -qq install -y iproute2 socat python3-aiohttp; then touch /tmp/rvm-k3s-prepared; fi",
  "terminals": [{
    "name": "rvm-k3s-worker-probe",
    "command": "timeout 900 bash -c 'until test -x /tmp/rvm-k3s-worker-start.sh; do sleep 2; done; exec /tmp/rvm-k3s-worker-start.sh'"
  }]
}
```

```sh
grok env get --repo github.com/OWNER/REPO   # save its environment.json for rollback
grok env deploy --repo github.com/OWNER/REPO probe-env.json
# after the agent starts: upload the worker script and tokens over SSH, chmod +x
grok env deploy --repo github.com/OWNER/REPO restore-env.json   # {"terminals": []}
```

Both deploys returned `"result":"saved"`, and a read-back after the restore matched the original `{"terminals": []}`. Grok runs `start`, then `terminals`, each time an agent starts ([setup](https://docs.grok.com/build/agents-window/cloud-agent/setup)). `grok env deploy` comes from the CLI's own help; docs.grok.com does not describe it. rvm-gauntlet's own boot terminal uses the same mechanism ([architecture](architecture.md)).

## Recommended architecture

```mermaid
flowchart LR
  classDef setup fill:#dbeafe,stroke:#3b82f6,color:#1e3a5f
  classDef success fill:#bbf7d0,stroke:#16a34a,color:#14532d
  classDef optional fill:#f3e8ff,stroke:#9333ea,color:#581c87

  subgraph durable["Hosts you control"]
    cp["Control plane + datastore<br/>API on private network only"]
    dw["Durable workers<br/>stateful pods, PVs"]
  end
  net["Private L3 network<br/>kernel WireGuard or Tailscale"]
  subgraph managed["Grok VMs"]
    mw["Preemptible workers<br/>taint rvm.capacity=preemptible"]
    jobs["Or: job runners polling<br/>an HTTPS queue"]
  end
  cp <--> net
  dw <--> net
  net <-.->|optional| mw
  jobs -->|HTTPS out| cp

  class cp,dw,net setup
  class mw,jobs optional
```

1. Run the control plane, datastore, and persistent volumes on hosts you control. Keep the API off the public internet.
2. Connect durable nodes over a kernel L3 network. Tailscale's DERP and [peer relays](https://tailscale.com/docs/features/peer-relay) carry traffic when a direct path fails, at higher latency.
3. Use Grok VMs for disposable workers. Join them with a `NoSchedule` taint, schedule only stateless pods that tolerate it, and assign a unique overlay IP per node. For batch work, let the VM pull jobs over HTTPS and upload results.
4. Replace the quick tunnel. Quick tunnels are for testing and have no uptime guarantee ([Cloudflare](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/)); a named tunnel or a tailnet keeps the relay reachable.

### Keep Grok sessions active

Run this from a host you control, using the ID of a VM started with `--rvm-no-gauntlet`.

```sh
while :; do
  rvm-gauntlet status "$id"
  sleep 30
done
```

For a finished VM-only Grok session, `status` sends a follow-up. It skips that call while the session is running. In the lab, a follow-up moved one disposable session from `Finished` to `Running`. Grok documents that follow-ups refresh the idle timer and that idle VMs eventually hibernate and recycle. [Grok lifecycle and retention](https://docs.grok.com/build/agents-window/cloud-agent/security#what-data-is-stored-where-and-for-how-long)

The public beta API also accepts follow-ups at `POST /v1/agents/{id}/runs` with an API key. It returns `409 agent_busy` if a run is already active. The lab used the CLI-login path. [Cloud Agents API](https://docs.grok.com/build/agents-window/cloud-agent/api/endpoints#send-a-follow-up-or-steer)

A worker reached the Connect endpoint and received HTTP 401 without credentials. With authorization, it could send a follow-up as soon as the turn finishes, while the VM is still awake. Whether steering an active turn also refreshes the idle timer is unverified. Once the VM hibernates, its own heartbeat stops. Run recovery on the control-plane host and keep the Grok credential there.

In one idle probe, a detached guest process sent HTTPS heartbeats every 30 seconds. The last arrived 14 minutes 45 seconds after the turn was first observed as `Finished`, and the next heartbeat never arrived. A follow-up restored the same kernel boot and the original process resumed sending. Guest uptime advanced only 16.5 seconds during a 203-second wall-clock gap. This VM paused about 15 minutes after the turn ended despite outbound traffic. The timing is a single observation.

Check Kubernetes `Ready` separately. If the worker fails to return after a bounded recovery window, replace it and rejoin with a fresh node identity. The follow-up test verified session state only. VM identity and running processes can be lost on recycle.

### Preemption constraints

- Grok stops running processes when it snapshots a build environment. The runtime idle limit is unpublished, so a worker can disappear without notice. [Builds](https://docs.grok.com/build/agents-window/cloud-agent/builds) · [Runtime lifecycle](https://docs.grok.com/build/agents-window/cloud-agent/security)
- Kubernetes keeps pods bound to an unreachable node for 300 s by default; set a shorter `tolerationSeconds` on pods meant for these nodes ([taints](https://kubernetes.io/docs/concepts/scheduling-eviction/taint-and-toleration/)).
- Graceful node shutdown is off by default, and a VM that disappears never runs it. After confirming a node is gone, the `node.kubernetes.io/out-of-service` taint force-deletes its pods ([node shutdown](https://kubernetes.io/docs/concepts/cluster-administration/node-shutdown/)).
- A PodDisruptionBudget cannot prevent an involuntary disruption such as a VM disappearing ([disruptions](https://kubernetes.io/docs/concepts/workloads/pods/disruptions/)).

## Tailscale options

| Option | What it is | Fit |
| --- | --- | --- |
| Kernel `tailscaled` | TUN interface with tailnet routing. Needs `/dev/net/tun` and extra capabilities. | Best underlay for durable nodes. Grok documents only userspace mode ([VPN](https://docs.grok.com/build/agents-window/cloud-agent/vpn)). |
| Userspace `tailscaled` | SOCKS5 or HTTP proxy, no interface ([docs](https://tailscale.com/kb/1112/userspace-networking)). | Reaches a private API or queue. Cannot carry CNI traffic. |
| [Tailcat](https://github.com/tailscale/tailcat) | Userspace WireGuard with no control plane: TCP/UDP forwarding, SOCKS, SSH. No TUN device. Starts on DERP and moves to direct UDP when hole punching works. | Transport to an authenticated relay, as in the lab. |
| [Tailscale Kubernetes operator](https://tailscale.com/kb/1236/kubernetes-operator) | API server proxy, ingress, egress, subnet routers, multi-cluster routing. | Exposes the API or Services to a tailnet. The page does not cover pod networking, so do not use it as a CNI. |
| [ContainerScale](https://github.com/aaomidi/ContainerScale) | Community CNI plugin that attaches each container to a tailnet with an auth key. Marked in development; its author has not tried Kubernetes. | Experiment only. Not a Tailscale project. |
| [K3s `--vpn-auth`](https://docs.k3s.io/networking/distributed-multicloud) | Experimental K3s integration with Tailscale as the node network. | Needs kernel Tailscale on every node, which the managed VMs did not reach. |
| [tailscale-orb](https://github.com/orbiously/tailscale-orb) | Community CircleCI orb that joins a CI build host to a tailnet. Uncertified. | Not a Kubernetes networking component. |

## References

- K3s: [requirements](https://docs.k3s.io/installation/requirements), [agentless servers](https://docs.k3s.io/advanced#running-agentless-servers-experimental), [Flannel backends](https://docs.k3s.io/networking/basic-network-options), [distributed multicloud](https://docs.k3s.io/networking/distributed-multicloud)
- k0s: [networking](https://docs.k0sproject.io/stable/networking/), [architecture](https://docs.k0sproject.io/stable/architecture/), [`k0s worker`](https://docs.k0sproject.io/stable/cli/k0s_worker/)
- Tailscale: [DERP](https://tailscale.com/kb/1232/derp-servers), [Docker parameters](https://tailscale.com/docs/features/containers/docker/docker-params)
- Grok: [configuration in code](https://docs.grok.com/build/agents-window/cloud-agent/configuration-in-code), [network security](https://docs.grok.com/build/agents-window/cloud-agent/security-network)
- Cloudflare: [Tunnel FAQ](https://developers.cloudflare.com/cloudflare-one/faq/cloudflare-tunnels-faq/) (WebSocket support)
