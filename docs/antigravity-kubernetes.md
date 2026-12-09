# Antigravity Kubernetes trial

The Antigravity trial reached an authenticated overlay relay but never registered a Kubernetes node. Antigravity stays out of the Grok cluster and its worker network. [VM benchmarks and SSH results](vm-benchmarks.md)

| Check | Result |
| --- | --- |
| Direct guest routing | Two guests both used `192.168.0.2`. A socat probe got its own nonce and `ip route get` reported `dev lo`. |
| Kernel support | `sudo` could create a TUN interface. Creating a WireGuard interface returned `Unknown device type`. |
| k0s trial | The guest connected over a WebSocket and started the worker with a bridge CNI. The controller approved the kubelet CSR and saw a k0s autopilot lease, but no Kubernetes Node or kubelet lease renewal appeared. |
| Reachability | The controller's later overlay ping to the guest got no replies. No throughput result was recorded. |

The managed terminal worked when the SSH bootstrap was refused. Each new conversation starts in a fresh environment, and keepalive was not verified. Both disposable trial conversations were deleted. [Remote agents](https://antigravity.google/docs/remote-agents/)
