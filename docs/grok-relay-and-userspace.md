# Grok VM location and userspace networking

## Placement and relay options

The four tested workers preferred Ashburn in Tailscale `netcheck`. Earlier Cloudflare traces returned `IAD`. Cursor classifies the observed `3.41.214.64/26` egress block as `anyrun-aws-use1-prod-96n7`, and AWS maps it to `us-east-1`. This identifies the egress region and a nearby relay location. The provider did not expose a VM data center, availability zone, or placement guarantee. [Cursor egress ranges](https://cursor.com/docs/ips.json) · [AWS IP ranges](https://docs.aws.amazon.com/vpc/latest/userguide/aws-ip-ranges.html)

Eight TCP connects per worker and endpoint gave indistinguishable medians of 0.63–0.68 ms across public AWS us-east-1, AWS us-east-2, and Hetzner Ashburn endpoints. These connection times cannot establish physical placement. Three 20 MiB HTTPS range downloads per worker from the Ashburn speed-test endpoint had medians of 1.34 and 1.58 Gbps. Short cached HTTPS downloads do not predict relay capacity, but the workers can receive well above 23 Mbps on this path.

## Regional EC2 peer relay

Headscale stays on the local control host. The relay VM in AWS `us-east-1` runs Tailscale and exposes UDP 40000 on a static public IPv4 address. A systemd service on the relay runs [the Headscale TCP forward](../scripts/grok-headscale-forward.sh) through Tailcat. This connection carries control traffic. Worker packets go over UDP through EC2 and stay encrypted between the workers. Direct local-host links remain available. [Tailscale Peer Relays](https://tailscale.com/docs/features/peer-relay)

The lab started Headscale 0.29.8 on a copy of the 0.28 database and verified all four approved pod routes before switching the local listener. The original container and volume are the rollback point. Enroll the EC2 device with the relay tag, and add a worker-scoped grant for `tailscale.com/cap/relay`. On the relay, run `tailscale set --relay-server-port=40000 --relay-server-static-endpoints=PUBLIC_IP:40000`. Check `tailscale ping` and `tailscale status` on both workers for `peer-relay`. Public DERP remains available as a fallback. [Headscale upgrade notes](https://headscale.net/stable/setup/upgrade/)

All four Grok workers returned 20 of 20 nonce UDP probes to the EC2 address. Per-worker median RTTs were 1.67, 2.11, 1.52, and 1.12 ms. These probes measure the worker-to-EC2 underlay leg.

### k0s worker comparison

Same two Grok workers and pod namespaces, with public DERP first and the EC2 `t4g.micro` peer relay second. Each cell has 20 ICMP probes and five four-second single-stream TCP receiver measurements after a one-second warmup. Each UDP loss result is one five-second test at a 100 Mbps offered rate with 1,200-byte datagrams. Tailscale confirmed the path before and after each cell. Public DERP used Ashburn from C and New York from D.

| Direction and endpoint | DERP RTT (ms) | EC2 RTT (ms) | DERP TCP (Mbps) | EC2 TCP (Mbps) | DERP UDP loss | EC2 UDP loss |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| C to D, node | 15.70 | 2.73 | 22.8 | 847.3 | 53.01% | 0.02% |
| C to D, pod | 15.75 | 2.69 | 22.8 | 645.4 | 53.05% | 0.00% |
| D to C, node | 15.90 | 2.53 | 22.8 | 662.2 | 55.89% | 0.02% |
| D to C, pod | 15.85 | 2.58 | 22.8 | 692.0 | 55.15% | 0.02% |

RTT and TCP values are medians. All ICMP probes returned. At 25 Mbps, UDP loss ranged from 0 to 0.17% on DERP and 0 to 0.03% on EC2. EC2 single-stream runs ranged from 517 to 1,220 Mbps. K3s also selected the peer relay in both directions. After restoring the micro, the two K3s pod directions gave 4.31 and 4.27 ms median RTT (20 of 20 replies), with no UDP loss at 25 or 100 Mbps. Three four-second TCP runs per direction gave medians of 1,358 and 247 Mbps, with ranges of 201 to 1,422 and 234 to 865 Mbps. The sample was variable and used a different worker pair. The local host still reached the k0s node by direct UDP at 257 to 258 ms and reached pods on both clusters over HTTP.

One 90-second, four-stream TCP test from C to D on the micro averaged 329 Mbps at the receiver. The first and last ten measured intervals averaged 1,085 and 178 Mbps at the sender. The EC2 ENA counters recorded 2,138 packet-rate allowance events during the test, with zero bandwidth allowance events. These measurements include burst behavior and do not establish an all-day throughput floor. [EC2 network credits and allowances](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-instance-network-bandwidth.html)

### EC2 sizing

Northern Virginia Linux on-demand prices, at 730 hours per month with one public IPv4 address and an 8 GiB gp3 volume. Network baselines are AWS instance specifications. Relay throughput also depends on packet rate, CPUs, and the worker path. Traffic charges and credits are excluded. [AWS Price List API](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/using-price-list-query-api.html) · [EC2 general purpose specs](https://docs.aws.amazon.com/ec2/latest/instancetypes/gp.html) · [Compute optimized specs](https://docs.aws.amazon.com/ec2/latest/instancetypes/co.html) · [IPv4 pricing](https://aws.amazon.com/vpc/pricing/) · [EBS pricing](https://aws.amazon.com/ebs/pricing/)

| Instance | Arm CPU | RAM | Network baseline | Monthly |
| --- | --- | ---: | ---: | ---: |
| `t4g.nano` | Graviton2 | 512 MiB | 32 Mbps | $7.36 |
| `t9g.nano` | Graviton5 | 512 MiB | 32 Mbps | $8.09 |
| `t4g.micro` | Graviton2 | 1 GiB | 64 Mbps | $10.42 |
| `t9g.micro` | Graviton5 | 1 GiB | 64 Mbps | $11.90 |
| `c6gn.medium` | Graviton2 | 2 GiB | 1.6 Gbps | $35.83 |

The same EC2 instance was resized to `t9g.nano` for a repeat of the k0s test. The disk, public IP, relay identity, and workers stayed the same. The nano rebooted just before its tests. The two sizes ran sequentially with different idle and credit histories.

| Direction and endpoint | Nano RTT (ms) | Nano TCP (Mbps, median and range) | Nano UDP loss at 100 Mbps |
| --- | ---: | ---: | ---: |
| C to D, node | 2.66 | 234.9 (203.0 to 1,421.8) | 0.01% |
| C to D, pod | 2.60 | 232.6 (220.6 to 1,055.8) | 0.00% |
| D to C, node | 2.63 | 207.6 (147.7 to 1,126.3) | 0.04% |
| D to C, pod | 2.51 | 215.3 (175.7 to 1,389.2) | 0.00% |

The nano also returned every ICMP probe. At 25 Mbps, UDP loss ranged from 0 to 0.04%. Its 90-second, four-stream test averaged 305 Mbps at the receiver. The first and last ten measured sender intervals averaged 839 and 230 Mbps. ENA reported zero bandwidth and packet-rate allowance events during that run.

The `t9g.nano` is the lower-cost choice for light workloads and delivered 93% of the micro's 90-second parallel throughput for 78% of the fixed monthly cost. The `t4g.micro` delivered about three times the repeated single-stream median and has twice the specified network baseline. Use it when large single TCP transfers are common. The short tests leave credit-exhausted throughput unmeasured. The `t4g.nano`, `t9g.micro`, and `c6gn.medium` were not benchmarked.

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
