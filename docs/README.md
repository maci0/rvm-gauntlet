# Sortie documentation

A backend supplies the machine. A profile runs the workload. Pair the [SSH backend](backend/ssh.md) with the [Blender profile](profiles/blender.md) to render on existing workers.

```mermaid
flowchart LR
    cli["sortie run"] -->|select backend| host["Provision or connect to machine"]
    host -->|launch profile| run["Shell, worker or batch job"]
    run -->|inspect session| ops["SSH, logs and status"]
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class cli,ops localTool
    class host,run machine
```

Diagram colors: blue for the launcher, amber for outside services and storage, green for the remote machine and what runs on it. Command flowcharts ([launch](architecture.md), [`rm`](recovery.md)) use blue for steps, amber for decisions, red for refusals and dropped work, green for the end state.

## Backends · where it runs

[Grok](backend/grok.md) · [Antigravity](backend/agy.md) · [SSH](backend/ssh.md) · [External provider](backend/provider.md)

## Profiles · what it runs

- **Review or inspect:** [Gauntlet](profiles/gauntlet.md) · [Shell](profiles/shell.md)
- **Join a cluster:** [k0s](profiles/k0s.md) · [Nomad](profiles/nomad.md)
- **Run a job:** [Blender](profiles/blender.md) · [Custom script](profiles/custom.md)
- **Measure a machine:** [Bench](profiles/bench.md) · [Geekbench](profiles/geekbench.md)

## Operate and troubleshoot

- [CLI usage and prerequisites](../README.md#usage)
- [Recovery and failure handling](recovery.md)
- [Architecture and provider protocol](architecture.md)
- [Threat model](THREAT_MODEL.md) and [security reporting](../SECURITY.md)

## Measurements and deployment notes

- [VM limits and benchmarks](labs/vm-benchmarks.md)
- [k0s over Tailscale on Grok](labs/grok-tailscale-kubernetes.md)
- [Grok CNI performance](labs/grok-cni-performance.md)
- [Grok relay and userspace networking](labs/grok-relay-and-userspace.md)
- [Antigravity Kubernetes trial](labs/antigravity-kubernetes.md)
- [Grok dashboard API](labs/grok-dashboard-api.md): dashboard routes and which the grok CLI login reaches
- [Rendezvous providers](rendezvous/README.md): how a cloud VM reports its address (ntfy, gitref)
- [Address discovery without ntfy, and profile end-to-end runs](labs/address-discovery-and-profile-e2e.md)

## Project records

[Roadmap](../roadmap.md) · [Deferred ideas](IDEAS.md) · [Evidence and provenance](provenance.md)
