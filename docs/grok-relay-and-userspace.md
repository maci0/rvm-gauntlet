# Grok VM location and userspace networking

## Placement and relay options

The four tested workers preferred Ashburn in Tailscale `netcheck`. Earlier Cloudflare traces returned `IAD`. Cursor classifies the observed `3.41.214.64/26` egress block as `anyrun-aws-use1-prod-96n7`, and AWS maps it to `us-east-1`. This identifies the egress region and a nearby relay location. The provider did not expose a VM data center, availability zone, or placement guarantee. [Cursor egress ranges](https://cursor.com/docs/ips.json) · [AWS IP ranges](https://docs.aws.amazon.com/vpc/latest/userguide/aws-ip-ranges.html)

Eight TCP connects per worker and endpoint gave indistinguishable medians of 0.63–0.68 ms across public AWS us-east-1, AWS us-east-2, and Hetzner Ashburn endpoints. These connection times cannot establish physical placement. Three 20 MiB HTTPS range downloads per worker from the Ashburn speed-test endpoint had medians of 1.34 and 1.58 Gbps. Short cached HTTPS downloads do not predict relay capacity, but the workers can receive well above 23 Mbps on this path.

The existing Headscale control server can stay local. A separate Ashburn relay can forward data between the workers. A Tailscale Peer Relay needs a reachable UDP port, a relay grant, and a Headscale release with grant support. A custom DERP is the TCP/TLS fallback, with a public HTTPS endpoint and UDP STUN when using Headscale's embedded server. No regional host was provisioned for this test. [Tailscale Peer Relays](https://tailscale.com/docs/features/peer-relay) · [Headscale grants release](https://github.com/juanfont/headscale/releases/tag/v0.29.0) · [Headscale DERP](https://headscale.net/stable/ref/derp/)

The next regional trial needs a host in `us-east-1` with a stable public UDP endpoint. Use a separate Headscale instance or back up and upgrade the existing 0.28 controller before testing relay grants. Enroll the relay, set `tailscale set --relay-server-port=40000`, and grant `tailscale.com/cap/relay` to the test workers. An isolated Headscale 0.29.8 instance accepted that grant in a policy check. Verify that `tailscale ping` or `tailscale status` identifies `peer-relay`, then repeat the same pod and node benchmarks. Keep public DERP available as fallback. [Peer Relay setup](https://tailscale.com/docs/features/peer-relay#step-1-configure-a-device-as-a-peer-relay) · [Headscale upgrade notes](https://headscale.net/stable/setup/upgrade/)

All four workers have established direct Tailscale UDP to this host. An isolated Linux namespace model also sent 299 packets each way through a reachable UDP endpoint under destination-dependent NAT. The model received zero direct peer packets in the same hard-NAT setup and nearly all direct packets in its easy-NAT control. This verifies the topology in the model. The throughput of a regional Peer Relay, private DERP, or WireGuard hub remains unmeasured.

## Tailcat over public DERP

Tailcat is a userspace TCP and UDP forwarding tool without a host TUN device. For this test it forwarded a loopback iperf3 listener on one Grok VM to a loopback client on the other. Both VMs stayed on the same worker pair, and the responder used a fixed public DERP region. Each direction had three four-second TCP runs after a one-second warmup. Figures are median receiver rates.

| Relay | Mean ping from the prior 15-sample trial | TCP A to B | TCP B to A |
| --- | ---: | ---: | ---: |
| Ashburn | 9.44 ms | 22.19 Mbps | 22.28 Mbps |
| New York | 16.77 ms | 22.19 Mbps | 22.02 Mbps |

The earlier 4 MiB HTTP transfer through New York measured 21.7 Mbps in both directions. Tailcat is suitable for forwarding individual services. The [kernel Tailscale CNI trials](grok-cni-performance.md) carried full pod CIDRs at about 23 Mbps on the same public relay class. [Tailcat](https://github.com/tailscale/tailcat)

## ZeroTier userspace sockets

The published `libzt` 1.8.4 Python wheel could not import on this Linux host because of an undefined `LinuxNetLink` symbol. The native `libzt` build at `a707ea6` worked after a compiler include fix. A temporary, private ZeroTier One 1.14.2 controller authorized new userspace nodes. No system ZeroTier client joined the test network and no TUN interface was created for the trial. [ZeroTier socket API](https://docs.zerotier.com/sockets/)

The probe used a one-byte TCP request and reply for RTT, then three 4 MiB transfers in each direction. With the existing Tailscale interfaces visible, the Grok VM pair measured **14.99 ms** median RTT, **20.29 Mbps** upload and **18.99 Mbps** download. The SDK announced a direct peer path, but Tailscale was available underneath. This result alone did not establish a separate direct underlay.

With the Tailscale and other virtual interfaces excluded and fresh identities on both VMs, the SDK explicitly reported a relayed peer. The isolated VM pair measured **317.22 ms** median RTT (317.08–318.24 ms), **4.23 Mbps** median upload, and **4.24 Mbps** median download. The SDK sockets were bound only to the physical guest NIC during this trial. This separates the relay result from the earlier run that could use the existing Tailscale fabric. [ZeroTier NAT and relaying](https://docs.zerotier.com/roots/#nat-behavior-and-relaying)

The local host reached a Grok VM over ZeroTier at **254.51 ms** median RTT. Median upload was **1.67 Mbps** across three samples. Median download was **4.41 Mbps** across two completed samples. The final download hit the test time limit. The SDK can carry application sockets without a host TUN interface. Kubernetes pod routing still needs a host network interface or a separate forwarding adapter.

## Direct path to the local host

The local egress reached Cloudflare's Singapore edge (`SIN`). This host reached both k0s workers through direct Tailscale UDP. On each path, 20 ICMP packets reached both the node and pod. The direct long-haul route still took about 250 ms. The pod path added at most 1 ms to the median in this test.

| Worker | Median RTT to node / pod | Host to node / pod, one TCP stream | Node / pod to host, one TCP stream |
| --- | ---: | ---: | ---: |
| `rvm-grok-c` | 254 / 254 ms | 29.3 / 35.0 Mbps | 109.5 / 104.2 Mbps |
| `rvm-grok-d` | 249 / 250 ms | 23.6 / 32.4 Mbps | 96.8 / 96.3 Mbps |

The TCP columns are receiver-side medians from five trials per cell, apart from four successful trials from the host to worker C's pod. One control connection closed unexpectedly. Direct Tailscale is the measured choice for local file transfers. An Ashburn relay targets worker-to-worker traffic. It would add a hop to this already-direct host path.

The worker-to-host throughput rows use iperf3 reverse mode on a host-initiated TCP connection. The lab ACL allows workers to initiate connections to the controller only on its API and Konnectivity ports. Host-to-worker runs had more TCP retransmits. The cause of that asymmetry remains unverified.

Worker-initiated median RTT from node and pod was 253.0 and 253.5 ms on worker C, and 237.0 and 238.5 ms on worker D. Each sent 20 pings with no loss. Ten fresh HTTPS connections from each worker to the local k0s API had median TCP connect times of 254 and 238 ms and completed in 768 and 718 ms, respectively.

Four TCP streams raised median node throughput to **128.1 and 184.4 Mbps** from the host to workers C and D, and **441.1 and 488.6 Mbps** in the reverse direction. Each value is the median of three runs. The gain was for bulk transfer. Round-trip latency stayed governed by the long-haul path.

In one direct UDP run per worker, direction, and offered rate, 50, 90, and 150 Mbps from the host arrived at about 47.5, 85.4–85.6, and 142.8 Mbps. In the reverse direction the receivers measured about 50, 90, and 150 Mbps. The initial sweep captured rates only. A repeat at 150 Mbps on worker C delivered 149.6 Mbps at 0.30% loss from the host and 150.0 Mbps at 0.00% loss in reverse. These runs do not establish a UDP capacity limit.
