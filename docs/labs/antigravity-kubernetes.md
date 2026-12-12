# Antigravity k0s compatibility

Antigravity’s k0s worker join remains unverified. It stays separate from the Grok cluster and worker network. [VM benchmarks and SSH results](vm-benchmarks.md)

| Check | Result |
| --- | --- |
| Direct guest routing | Two guests shared `192.168.0.2`. A socat probe received its own nonce over loopback. |
| Kernel support | TUN creation worked with sudo. The kernel rejected the WireGuard device type. |
| k0s registration | The worker bootstrapped over an authenticated WebSocket relay with a bridge CNI. Its kubelet CSR was approved, but no Node registered or kubelet lease renewed. |
| Remote access | The managed terminal worked after SSH bootstrap refusal. Each new conversation starts in a fresh environment. |

[Antigravity remote agents](https://antigravity.google/docs/remote-agents/)
