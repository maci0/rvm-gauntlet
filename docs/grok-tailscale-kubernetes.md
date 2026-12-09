# Kubernetes over Tailscale on Grok VMs

K3s and k0s each ran on two separate Grok workers with their control planes in local Docker. Standard bridge and host-local CNI plugins attach pods to each worker. Kernel Tailscale carries the pod CIDRs between workers and makes them reachable from the local host.

Grok documents userspace Tailscale for managed agents. The four tested Ubuntu 24.04 workers with kernel 6.18.67 also ran kernel-mode Tailscale on `rvmts0` with a 1280-byte MTU, and routed pod CIDRs through that interface. Here kernel mode refers to the kernel TUN interface and host routing. The `tailscaled` process still handles WireGuard encryption. This depends on the guest exposing `/dev/net/tun` and granting `CAP_NET_ADMIN` to the process that starts `tailscaled --tun=rvmts0`. After a VM image change, check `ip tuntap show dev rvmts0`, confirm the peer pod CIDRs appear in `ip route show table 52`, and run a cross-node pod request. [Grok VPN setup](https://docs.grok.com/build/agents-window/cloud-agent/vpn#tailscale)

See [Grok CNI performance](grok-cni-performance.md) for paired node and pod benchmarks and regional relay trials.

```mermaid
flowchart LR
  subgraph local["Local host"]
    kubectl["kubectl and HTTP clients"]
    ts["Kernel Tailscale<br/>100.103.44.1"]
    hs["Headscale<br/>loopback 17080"]
    k3["K3s API<br/>16443"]
    k0["k0s API and Konnectivity<br/>26443 and 28132"]
    keep["Keepalive user service"]
    kubectl --> k3
    kubectl --> k0
    kubectl --> ts
    ts --- k3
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

The lab saved two private kubeconfigs. The API endpoints are bound to loopback and the controller's tailnet IP.

```sh
kubectl --kubeconfig=.scratch/tailscale-lab/k3s.kubeconfig get nodes,pods -o wide
kubectl --kubeconfig=.scratch/tailscale-lab/k0s.kubeconfig get nodes,pods -o wide
curl http://10.42.0.3:8080/
curl http://10.244.0.4:8080/
```

The curl targets are the test pods from this run. Read current pod IPs with `kubectl get pods -o wide`. Add a toleration for `rvm.capacity=preemptible:NoSchedule` to workloads on these nodes. Both clusters passed bidirectional cross-node pod HTTP, pod DNS, ClusterIP HTTP, direct pod HTTP from this host, and NodePort HTTP through the other worker. A two-replica Deployment with required hostname anti-affinity scheduled one running container on each worker in both clusters. CoreDNS needed a worker toleration. k0s also needed `enable-aggregator-routing: "true"` under `spec.api.extraArgs` for its metrics API.

## Reproduce the network

1. Run Headscale on the control host with a private address range inside `100.64.0.0/10`. This setup uses `100.103.44.0/24`, Headscale 0.29.8, and Tailscale 1.106.4. Bind Headscale to loopback and use Tailcat to forward that single raw TCP port on each VM. Headscale control traffic is separate from WireGuard pod traffic. Enroll the host and each VM with short-lived, single-use keys delivered through SSH stdin. Use kernel mode on `rvmts0`, `--accept-routes=true`, and `--accept-dns=false`. Workers also set `--snat-subnet-routes=false`.
2. Give K3s `--flannel-backend=none --disable-network-policy`, an agentless API, and the controller's real tailnet address and published port in `--advertise-address` and `--advertise-port`. Give k0s `network.provider: custom` and `api.externalAddress` set to the controller tailnet IP. Use disjoint pod ranges and set each worker's node IP to its tailnet address. Restrict the tailnet ACL to the Kubernetes endpoints and cluster traffic.
3. Install the standard `bridge`, `host-local`, `loopback`, and `portmap` CNI binaries in `/opt/cni/bin` on these versions. Both runtimes used `/etc/cni/net.d`. Get the assigned `spec.podCIDR` from the Node and run [the CNI setup script](../scripts/grok-tailscale-cni.sh) as root on that worker. On the controller, run `scripts/grok-approve-pod-route.sh HEADSCALE_CONTAINER KUBECONFIG NODE`. It matches the node's tailnet name and IP and approves only its assigned CIDR. The worker script handles both nft and legacy iptables when the guest's Docker firewall sets legacy forwarding to DROP.
4. Run [the keepalive script](../scripts/grok-keepalive.sh) on the control host with the exact Grok worker session IDs. This lab runs it as a user systemd unit named `rvm-grok-keepalive`. After a controlled end to a k0s worker's turn, the service resumed the session. Check `journalctl --user -u rvm-grok-keepalive` and Kubernetes Node readiness. On permanent VM loss, remove its stale Node and Headscale route, then enroll a replacement with a fresh node identity and approve its new pod CIDR.

The [Headscale TCP forward](../scripts/grok-headscale-forward.sh) checks the loopback health endpoint and restarts Tailcat after three failures. It sets Tailcat's `TS_DEBUG_ALWAYS_USE_DERP=true` for these control connections so they cannot depend on the tailnet they bootstrapped. Pod traffic uses normal kernel Tailscale path selection. For a permanent control endpoint, serve Headscale over HTTPS through a transport that supports its protocol upgrade.

The Headscale forward recovered after a control transport restart. k0s briefly reported `No agent available` for `kubectl exec` after its routes returned. If it persists, restart `daemonset/konnectivity-agent` in `kube-system` and wait for its pods to reconnect.

The setup uses IPv4 pod routing. Kubernetes NetworkPolicy enforcement and automatic VM replacement are outside this lab. The local Tailcat, Tailscale, and keepalive services are transient systemd units. Persist them and the Docker control planes before relying on control-host reboot recovery.
