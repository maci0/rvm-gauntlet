# k0s over Tailscale on Grok VMs

The k0s controller runs in local Docker with two preemptible Grok workers. Standard bridge and host-local CNI plugins attach pods on each worker; kernel Tailscale carries the pod CIDRs between workers and to the local host.

Grok documents userspace Tailscale for managed agents. The tested k0s workers (Ubuntu 24.04, kernel 6.18.67) also ran kernel-mode Tailscale on `rvmts0` with a 1280-byte MTU and routed pod CIDRs through it. Kernel mode here means the kernel TUN interface and host routing; `tailscaled` still does WireGuard encryption. It needs the guest to expose `/dev/net/tun` and grant `CAP_NET_ADMIN` to the process that starts `tailscaled --tun=rvmts0`. After a VM image change, check `ip tuntap show dev rvmts0`, confirm the peer pod CIDRs appear in `ip route show table 52`, and run a cross-node pod request. [Grok VPN setup](https://docs.grok.com/build/agents-window/cloud-agent/vpn#tailscale)

Paired node and pod benchmarks and regional relay trials: [Grok CNI performance](grok-cni-performance.md).

```mermaid
flowchart LR
  subgraph local["Local host"]
    kubectl["kubectl and HTTP clients"]
    ts["Kernel Tailscale<br/>100.103.44.1"]
    hs["Headscale<br/>loopback 17080"]
    k0["k0s API and Konnectivity<br/>26443 and 28132"]
    keep["Keepalive user service"]
    kubectl --> k0
    kubectl --> ts
    ts --- k0
  end
  subgraph grok["Grok VMs"]
    node["Worker A<br/>Kernel Tailscale"]
    peer["Worker B<br/>Kernel Tailscale"]
    bridge["Worker A pods<br/>CNI bridge and pod CIDR"]
    pods["Worker B pods<br/>CNI bridge and pod CIDR"]
    node --- bridge
    peer --- pods
  end
  node -. "Tailcat TCP to Headscale" .-> hs
  peer -. "Tailcat TCP to Headscale" .-> hs
  node <-->|"WireGuard over Tailscale, DERP when needed"| ts
  peer <--> ts
  relay["EC2 peer relay<br/>us-east-1, UDP 40000"]
  relay -. "Tailcat TCP to Headscale" .-> hs
  node <-->|"WireGuard packets over UDP"| relay
  peer <-->|"WireGuard packets over UDP"| relay
  keep -->|"Status and conditional follow-up"| lifecycle["Grok session API"]
```

## Local access

The API is reachable through the private kubeconfig on the controller. Keep the API, datastore, and persistent volumes on hosts you control.

```sh
kubectl --kubeconfig=.scratch/tailscale-lab/k0s.kubeconfig get nodes,pods -o wide
curl http://10.244.0.4:8080/
```

The curl target is a lab test pod; read current pod IPs with `kubectl get pods -o wide`. Workloads on these nodes need a toleration for `rvm.capacity=preemptible:NoSchedule`; CoreDNS needs a worker toleration. k0s passed bidirectional cross-node pod HTTP, pod DNS, ClusterIP HTTP, direct pod HTTP from this host, and NodePort HTTP through the other worker. A two-replica Deployment with required hostname anti-affinity ran one container on each worker. The metrics API needs `enable-aggregator-routing: "true"` under `spec.api.extraArgs`.

## Reproduce the network

1. Run Headscale on the control host with a private address range inside `100.64.0.0/10` (this setup: `100.103.44.0/24`, Headscale 0.29.8, Tailscale 1.106.4). Bind Headscale to loopback and use Tailcat on each VM to forward that single raw TCP port. Headscale control traffic is separate from WireGuard pod traffic. Enroll the host and each VM with short-lived, single-use keys delivered over SSH stdin. Use kernel mode on `rvmts0`, `--accept-routes=true`, and `--accept-dns=false`; workers also set `--snat-subnet-routes=false`.
2. Set k0s `network.provider: custom`, `network.podCIDR: 10.244.0.0/16`, and `api.externalAddress` to the controller tailnet IP (the lab uses API port 26443 and Konnectivity agent port 28132). Set each worker's node IP to its unique tailnet IP. Scope access to the k0s endpoints and worker traffic.
3. Install the standard `bridge`, `host-local`, `loopback`, and `portmap` CNI binaries in `/opt/cni/bin`; k0s reads `/etc/cni/net.d`. Get the assigned `spec.podCIDR` from the Node and run [the CNI setup script](../scripts/grok-tailscale-cni.sh) as root on that worker with `k0s POD_CIDR TAILSCALE_BINARY SOCKET`. On the controller, run `scripts/grok-approve-pod-route.sh HEADSCALE_CONTAINER KUBECONFIG NODE`; it matches the node's tailnet name and IP and approves only its assigned CIDR. The worker script handles both nft and legacy iptables when the guest's Docker firewall sets legacy forwarding to DROP.

The [Headscale TCP forward](../scripts/grok-headscale-forward.sh) checks the loopback health endpoint and restarts Tailcat after three failures. It sets Tailcat's `TS_DEBUG_ALWAYS_USE_DERP=true` so these control connections cannot depend on the tailnet they bootstrapped; pod traffic uses normal kernel Tailscale path selection. For a permanent control endpoint, serve Headscale over HTTPS through a transport that supports its protocol upgrade.

If `kubectl exec` reports `No agent available` after the routes recover, restart `daemonset/konnectivity-agent` in `kube-system` and wait for its pods to reconnect.

Pod routing is IPv4. Kubernetes NetworkPolicy enforcement and automatic VM replacement are outside this lab. The local Tailcat, Tailscale, and keepalive services are transient systemd units: persist them and the Docker control plane before relying on recovery after a control-host reboot.

## Keep Grok sessions active

Run [the keepalive script](../scripts/grok-keepalive.sh) on the control host with the Grok VM-only session IDs; it polls `status` every 30 seconds. Set `RVM_KEEPALIVE_BIN` to the launcher that owns those sessions. The live lab uses `rvm-gauntlet` and the `rvm-grok-keepalive` user service.

`status` can send a follow-up to a finished VM-only session and skips it while the agent is running. Keep the Grok credential on the control host so recovery can continue while the guest is paused. In one idle probe, outbound heartbeats stopped about 15 minutes after the turn ended and resumed on the same boot after a follow-up. Grok publishes no idle timeout. [Grok runtime lifecycle](https://docs.grok.com/build/agents-window/cloud-agent/security#what-data-is-stored-where-and-for-how-long)

Check `journalctl --user -u rvm-grok-keepalive` and Kubernetes Node readiness separately. On permanent VM loss, remove the stale Kubernetes Node and Headscale route, then enroll a replacement with a fresh node identity and approve its pod CIDR.

## Preemptible workloads

Use `rvm.capacity=preemptible:NoSchedule` and schedule stateless pods that tolerate it. For batch work, a VM can pull jobs over HTTPS and upload results. Keep persistent storage on durable workers.

Kubernetes evicts pods from an unreachable node after 300 seconds by default; set a shorter toleration for replaceable workloads as needed. A PodDisruptionBudget cannot prevent involuntary VM loss. Apply the out-of-service taint only after confirming the worker is shut down. [Taints and tolerations](https://kubernetes.io/docs/concepts/scheduling-eviction/taint-and-toleration/) · [Disruptions](https://kubernetes.io/docs/concepts/workloads/pods/disruptions/) · [Node shutdown](https://kubernetes.io/docs/concepts/cluster-administration/node-shutdown/)

## Tailscale options

Kernel Tailscale carries the pod routes; the bridge CNI attaches pods to the routed network. Userspace Tailscale gives individual services proxy access to a private API or queue. Tailcat forwards the Headscale TCP port; the Tailscale Kubernetes operator can expose the API or Services. [Userspace Tailscale](https://tailscale.com/kb/1112/userspace-networking) · [Tailcat](https://github.com/tailscale/tailcat) · [Kubernetes operator](https://tailscale.com/docs/kubernetes-operator)
