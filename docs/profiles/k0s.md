# k0s Kubernetes worker

```mermaid
flowchart LR
    A["Worker token"]
    B["k0s worker"]
    C["Kubernetes controller"]
    A -->|install over SSH| B
    B -->|register node| C
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class C service
    class B machine
```

Use one Linux x86_64 worker per host, with root or passwordless sudo and a network path to the controller. Generate a worker token on the controller. On the launcher, save `K0S_TOKEN=VALUE` in a mode-600 file:

```sh
k0s token create --role=worker
```

```sh
sortie run -d --env-file=k0s.env k0s
```

Sortie checks for the token before provisioning and uploads it over SSH. The profile installs a pinned, SHA-256-verified k0s binary, writes the token to a mode-600 file and runs `k0s worker` under a host lock. Arguments after `--` go to the worker. Its data and kubelet directories are separate from the default installation’s. `sortie rm` stops the worker, then runs `k0s reset` on those directories, which stops its pod containers; iptables rules kube-proxy wrote stay until the next reboot.

Set `NODE_IP` (comma-separated for dual stack), `NODE_NAME` (lowercase DNS name), `NODE_LABELS` or `NODE_TAINTS` in the env file to configure registration. Use `sortie logs ID` for startup errors and `kubectl get nodes` against the controller to check readiness. The cluster supplies the CNI. [Networking on Grok](../labs/grok-tailscale-kubernetes.md)
