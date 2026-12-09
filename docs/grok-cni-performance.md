# Grok Kubernetes network performance

The current setup uses standard bridge and host-local CNI plugins with kernel Tailscale routes for the pod networks. The Kubernetes API and Headscale run locally. Cross-worker packets take the worker-to-worker Tailscale path. See the [setup and diagram](grok-tailscale-kubernetes.md).

See [Grok VM location and userspace networking](grok-relay-and-userspace.md) for relay placement, Tailcat, and ZeroTier trials.

## Can the data path be relay-free?

All four live managed workers passed UDP STUN, but mappings varied by destination, none reported a port mapping, and none had working internet IPv6. The private addresses repeat across guests. Earlier direct UDP tests received zero of 299 probes in each direction and kernel WireGuard never handshook. The system can use direct WireGuard when at least one side offers a reachable endpoint. No such worker endpoint was available on these managed VMs. [Tailscale NAT traversal](https://tailscale.com/blog/how-nat-traversal-works)

Grok explicitly says it does not offer VPC peering or customer-facing Google Private Service Connect. Its enterprise PrivateLink integration connects to supported private Git, registry, and webhook services over HTTPS. The documented integration excludes SSH, custom ports, and IPv6-only endpoint services. Desktop forwarding sends agent traffic to the local client through a proxy. These features do not give two managed workers a common routable subnet or an inbound UDP endpoint. [Enterprise network configuration](https://docs.grok.com/build/agents-window/enterprise/network-configuration#private-connectivity) · [Private connectivity](https://docs.grok.com/build/agents-window/cloud-agent/private-connectivity) · [Port forwarding](https://docs.grok.com/build/agents-window/cloud-agent/setup#preview-the-running-app)

For relay-free traffic across VMs, put self-hosted workers in one private VPC or LAN with distinct reachable IPs, then route the pod CIDRs natively. The Kubernetes control plane can remain here. The compute in that design comes from infrastructure you operate, which can include spot VMs. Within the managed pool, use hostname pod affinity to colocate latency-sensitive pods when their failure and capacity requirements allow it. [Managed versus self-hosted](https://docs.grok.com/build/agents-window/cloud-agent/self-hosted/choose-runtime) · [Kubernetes pod affinity](https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#inter-pod-affinity-and-anti-affinity)

Same-worker pod traffic averaged **0.045 ms** in both clusters and sustained the benchmark's **2 Gbps** cap in all three runs per cluster. The cap was deliberate, so this is a capacity lower bound.

## Same workers, node versus pod

Measured December 9, 2026. The same Alpine image ran on both the host and pod networks. Each row has 12 ICMP probes and five single-stream TCP iperf3 runs per direction. The TCP runs skipped one warmup second and measured four seconds. Rates are receiver-side Mbps. All ping samples returned.

| Cluster | Path | Mean RTT A to B / B to A | Median TCP | TCP range |
| --- | --- | ---: | ---: | ---: |
| K3s | Node IP | 14.22 / 12.01 ms | 22.85 Mbps | 22.72–23.03 Mbps |
| K3s | Pod IP | 10.91 / 12.22 ms | 22.85 Mbps | 22.73–23.04 Mbps |
| k0s | Node IP | 15.18 / 15.41 ms | 22.82 Mbps | 22.72–22.95 Mbps |
| k0s | Pod IP | 15.23 / 15.44 ms | 22.80 Mbps | 22.80–22.90 Mbps |

The tests did not resolve an added pod-network RTT penalty. K3s samples varied across successive runs. In k0s, mean pod RTT was within 0.06 ms of node RTT in both directions. The near-identical TCP rates are consistent with a bottleneck on the shared path. Tailscale documents that public DERP relays limit throughput. [Tailscale performance diagnostics](https://tailscale.com/docs/reference/troubleshooting/poor-performance-tailnet)

Four parallel TCP streams gave aggregate medians of 22.69 Mbps on K3s and 22.51 Mbps on k0s, from three runs each. UDP offered at 10 and 22 Mbps arrived at about 10 and 22 Mbps. At 30 Mbps offered, the receivers measured 23.09 and 23.17 Mbps. IPv4 ICMP packets with DF set worked at 1280 bytes and failed at 1281 bytes on both pod networks. Increasing the pod MTU alone would exceed the current Tailscale interface limit.

## Bridge versus point-to-point CNI

On both K3s VMs, the stock CNI `bridge` and `ptp` plugins configured separate test namespaces with host-local IPAM, 1280-byte MTU, and the same Tailscale routes. The default Kubernetes CNI stayed in place. Five TCP runs per direction used the same host iperf3 binary in both namespaces.

| CNI | Mean RTT A to B / B to A | Median TCP | TCP range |
| --- | ---: | ---: | ---: |
| `bridge` | 15.23 / 15.84 ms | 22.83 Mbps | 22.76–23.04 Mbps |
| `ptp` | 14.99 / 10.68 ms | 22.84 Mbps | 22.18–22.97 Mbps |

Throughput matched. RTT varied between runs, including on the bridge baseline. Neither trial established a reliable speed gain from changing CNI plugins.

## Regional relay comparison

Using the same K3s VMs, separate temporary Tailcat responders pinned to public Tailscale DERP returned 15 pings per region. Ashburn averaged **9.44 ms** (7.34–13.99 ms). New York averaged **16.77 ms** (16.28–18.54 ms).

On the same k0s workers, a temporary Tailscale preference test confirmed the relay in both directions before each run. Each row has 12 pod pings and three TCP runs per direction. The default preference was restored afterward.

| Confirmed region | Mean pod RTT A to B / B to A | Median TCP |
| --- | ---: | ---: |
| Ashburn | **8.58 / 10.55 ms** | 22.89 Mbps |
| New York | **16.07 / 16.07 ms** | 22.80 Mbps |

Ashburn cut latency without adding an operator-managed relay. Throughput remained about 23 Mbps. The temporary preference used a debug interface, so it is a measurement tool rather than a durable routing setting.

## CNI and transport choices

- Keep bridge and host-local as the default. They already satisfy the CNI contract and preserve pod IPs across the routed tailnet. Approve the exact Kubernetes-assigned CIDR with [the host-side route helper](../scripts/grok-approve-pod-route.sh), which matches the Kubernetes node name and tailnet IP before changing Headscale. [CNI plugins](https://github.com/containernetworking/plugins)
- K3s has an experimental `--vpn-auth` integration that can automate Tailscale enrollment and pod-route advertisement. It uses the same routed data path, so treat it as a bootstrap improvement. Route approval and source-IP preservation still need attention. This variant was reviewed in source and has not been tested in the lab. [K3s distributed multicloud](https://docs.k3s.io/networking/distributed-multicloud) · [K3s Flannel setup source](https://github.com/k3s-io/k3s/blob/main/pkg/agent/flannel/setup.go)
- For higher throughput, test an Ashburn UDP relay on a host with a public UDP endpoint. A Tailscale Peer Relay keeps the existing CNI and WireGuard path selection. Headscale v0.29 added the relay grants needed for this option. A separate kernel WireGuard hub with pod CIDRs in `AllowedIPs` is an alternative. The lab has no regional UDP host, so neither result has been measured. [Tailscale Peer Relays](https://tailscale.com/docs/features/peer-relay) · [Headscale v0.29](https://github.com/juanfont/headscale/releases/tag/v0.29.0) · [WireGuard](https://www.wireguard.com/quickstart/#nat-and-firewall-traversal-persistence)
- For network policy, test Cilium in native-routing mode on an isolated cluster while keeping Tailscale responsible for remote pod CIDRs. The tested image exposed kernel BTF and enabled BPF syscall, JIT and cgroup BPF. This is a prerequisite check only. The current CNI and relay rate give no evidence that switching to Cilium would improve cross-node latency. [Cilium native routing](https://docs.cilium.io/en/stable/network/concepts/routing/) · [Kernel requirements](https://docs.cilium.io/en/stable/operations/system_requirements/)
- Flannel `host-gw` expects direct Layer 2 next hops. The repeat guest IPs and Tailscale `/32` node addresses do not supply that network. Flannel WireGuard over Tailscale adds encryption, and VXLAN could not create a device on the earlier Grok image. k0s kube-router failed its ipset setup. Calico without encapsulation can rely on externally routed pod CIDRs, but routing must still be provided by the tailnet. The Tailscale operator handles service and API exposure alongside a CNI. [K3s networking options](https://docs.k3s.io/networking/basic-network-options) · [k0s CNI](https://docs.k0sproject.io/head/networking/) · [Tailscale operator compatibility](https://tailscale.com/docs/kubernetes-operator/reference/compatibility)
- Cursor documents userspace Tailscale for reaching private services and startup scripts for preparing the VM. The lab verified kernel mode on these Linux images with sudo. Native peer UDP had already failed on the tested NATs. Use the current provider network and startup docs when validating another image. [Cursor Cloud Agents](https://cursor.com/docs/cloud-agent) · [VPN](https://docs.grok.com/build/agents-window/cloud-agent/vpn) · [Network access](https://docs.grok.com/build/agents-window/cloud-agent/security-network) · [Startup scripts](https://cursor.com/docs/cloud-agent/setup)
