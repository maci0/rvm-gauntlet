# Grok cloud VM

```mermaid
flowchart LR
    A["Sortie"]
    B["Grok Cloud Agent"]
    C["Private ntfy topic"]
    A -->|request VM| B
    B -->|publish tailcat address| C
    C -->|poll address| A
    A -->|SSH over WireGuard| B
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
