# Nomad client

```mermaid
flowchart LR
    A["Server addresses"]
    B["Nomad client"]
    C["Nomad servers"]
    A -->|write client config| B
    B -->|register over private RPC| C
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class C service
    class B machine
```

Use a Linux x86_64 host with root or passwordless sudo. The client must reach existing Nomad servers over a private network. The generated configuration uses plaintext server RPC and binds the client HTTP API to loopback.

```sh
printf '%s\n' 'NOMAD_SERVERS=10.0.0.10:4647,10.0.0.11:4647' > nomad.env
sortie up --profile=nomad --env-file=nomad.env --detach
```

Replace the example addresses with your servers. Sortie checks for `NOMAD_SERVERS` before provisioning. The profile installs a pinned, SHA-256-verified Nomad binary, writes a client configuration and runs `nomad agent` as root. Arguments after `--` go to the agent.

Optional env keys are `NOMAD_DATACENTER`, `NOMAD_NODE_CLASS`, `NOMAD_NETWORK_INTERFACE` and `NODE_NAME`. Check registration with `nomad node status` against your cluster. Use `sortie logs ID` for client startup errors.
