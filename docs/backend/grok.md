# Grok cloud VM

```mermaid
flowchart LR
    A["Sortie"]
    B["Grok Cloud Agent"]
    D["Cloud VM · tailcat SSH"]
    C["Private ntfy topic"]
    A -->|request VM| B
    B -->|start tailcat| D
    B -->|publish tailcat address| C
    C -->|poll address| A
    A -->|SSH over WireGuard| D
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class B,C service
    class D machine
```

```sh
grok login
sortie up --backend=grok --profile=shell --detach
```

Use a clean, pushed GitHub branch and an unencrypted SSH file key. Sortie uses the local Grok login to start a Cloud Agent for the repo and branch. The VM starts tailcat with the launcher's public key and posts its WireGuard address to a random ntfy topic. Sortie reads the address and connects over SSH. Keep secrets out of `--message`, which Grok receives as prompt text.

For a detached session, run the polling script on a host you control, replacing ID with the printed session ID:

```sh
scripts/grok-keepalive.sh ID
```

It calls `sortie status` every 600 seconds by default. Set `SORTIE_KEEPALIVE_SECONDS` to change the interval. Sortie can reopen a finished turn while the VM is needed. Reauthenticate with `grok login` if the login expires. Explicit `sortie rm` releases the VM and permanently deletes its conversation. Cloud shell removal needs `--force`.

[Observed capacity](../labs/vm-benchmarks.md) · [Keepalive service](../labs/grok-tailscale-kubernetes.md#keep-grok-sessions-active)
