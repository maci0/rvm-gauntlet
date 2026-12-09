# Grok k0s network performance

The k0s setup uses standard bridge and host-local CNI plugins with kernel Tailscale routes for the pod networks. The Kubernetes API and Headscale run locally. Cross-worker packets take the worker-to-worker Tailscale path. See the [setup and diagram](grok-tailscale-kubernetes.md).

See [Grok VM location and userspace networking](grok-relay-and-userspace.md) for relay placement, Tailcat, and ZeroTier trials.

## Can the data path be relay-free?

The tested Grok workers passed UDP STUN, but mappings varied by destination, none reported a port mapping, and none had working internet IPv6. The private addresses repeat across guests. Direct UDP tests received zero of 299 probes in each direction and kernel WireGuard never handshook. The system can use direct WireGuard when at least one side offers a reachable endpoint. No such worker endpoint was available on these managed VMs. [Tailscale NAT traversal](https://tailscale.com/blog/how-nat-traversal-works)

Grok explicitly says it does not offer VPC peering or customer-facing Google Private Service Connect. Its enterprise PrivateLink integration connects to supported private Git, registry, and webhook services over HTTPS. The documented integration excludes SSH, custom ports, and IPv6-only endpoint services. Desktop forwarding sends agent traffic to the local client through a proxy. These features do not give two managed workers a common routable subnet or an inbound UDP endpoint. [Enterprise network configuration](https://docs.grok.com/build/agents-window/enterprise/network-configuration#private-connectivity) · [Private connectivity](https://docs.grok.com/build/agents-window/cloud-agent/private-connectivity) · [Port forwarding](https://docs.grok.com/build/agents-window/cloud-agent/setup#preview-the-running-app)

For relay-free traffic across VMs, put self-hosted workers in one private VPC or LAN with distinct reachable IPs, then route the pod CIDRs natively. The Kubernetes control plane can remain here. The compute in that design comes from infrastructure you operate, which can include spot VMs. Within the managed pool, use hostname pod affinity to colocate latency-sensitive pods when their failure and capacity requirements allow it. [Managed versus self-hosted](https://docs.grok.com/build/agents-window/cloud-agent/self-hosted/choose-runtime) · [Kubernetes pod affinity](https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#inter-pod-affinity-and-anti-affinity)

Same-worker pod traffic averaged **0.045 ms** on k0s and sustained the benchmark's **2 Gbps** cap in all three runs. The cap was deliberate, so this is a capacity lower bound.

## Same workers, node versus pod

Measured December 9, 2026. The same Alpine image ran on both the host and pod networks. Each row has 12 ICMP probes and five single-stream TCP iperf3 runs per direction. The TCP runs skipped one warmup second and measured four seconds. Rates are receiver-side Mbps. All ping samples returned.

| Path | Mean RTT A to B / B to A | Median TCP | TCP range |
| --- | ---: | ---: | ---: |
| Node IP | 15.18 / 15.41 ms | 22.82 Mbps | 22.72–22.95 Mbps |
| Pod IP | 15.23 / 15.44 ms | 22.80 Mbps | 22.80–22.90 Mbps |

The tests did not resolve an added pod-network RTT penalty. Mean pod RTT was within 0.06 ms of node RTT in both directions. The near-identical TCP rates are consistent with a bottleneck on the shared path. Tailscale documents that public DERP relays limit throughput. [Tailscale performance diagnostics](https://tailscale.com/docs/reference/troubleshooting/poor-performance-tailnet)

On k0s, four parallel streams gave a median aggregate 22.51 Mbps across three runs. UDP delivered about 10 and 22 Mbps at those offered rates, and 23.17 Mbps at 30 Mbps offered. IPv4 ICMP packets with DF set worked at 1280 bytes and failed at 1281 bytes. Match the pod MTU to the Tailscale interface.

## Regional relay comparison

On the same k0s workers, a temporary Tailscale preference test confirmed the relay in both directions before each run. Each row has 12 pod pings and three TCP runs per direction.

| Confirmed region | Mean pod RTT A to B / B to A | Median TCP |
| --- | ---: | ---: |
| Ashburn | **8.58 / 10.55 ms** | 22.89 Mbps |
| New York | **16.07 / 16.07 ms** | 22.80 Mbps |

Ashburn shortened the public DERP path. Both regions delivered about 23 Mbps. The [EC2 peer relay results](grok-relay-and-userspace.md#regional-ec2-peer-relay) measure the active UDP alternative.

## CNI and transport choices

- Keep bridge and host-local as the default. They already satisfy the CNI contract and preserve pod IPs across the routed tailnet. Approve the exact Kubernetes-assigned CIDR with [the host-side route helper](../scripts/grok-approve-pod-route.sh), which matches the Kubernetes node name and tailnet IP before changing Headscale. [CNI plugins](https://github.com/containernetworking/plugins)
- The [regional EC2 peer relay](grok-relay-and-userspace.md#regional-ec2-peer-relay) preserves the bridge CNI and the end-to-end WireGuard session. Headscale 0.29.8 stays on the local controller and grants relay access to the Grok workers.
- For network policy, test Cilium in native-routing mode on an isolated cluster while keeping Tailscale responsible for remote pod CIDRs. The tested image exposed kernel BTF and enabled BPF syscall, JIT and cgroup BPF. This is a prerequisite check only. The current CNI and relay rate give no evidence that switching to Cilium would improve cross-node latency. [Cilium native routing](https://docs.cilium.io/en/stable/network/concepts/routing/) · [Kernel requirements](https://docs.cilium.io/en/stable/operations/system_requirements/)
- k0s kube-router requires ipset, which the tested Grok workers lack. Use the custom bridge CNI on these images. [k0s networking](https://docs.k0sproject.io/stable/networking/)
