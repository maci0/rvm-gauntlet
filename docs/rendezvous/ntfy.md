# ntfy rendezvous

```mermaid
flowchart LR
    A["Sortie"]
    V["Cloud VM · tailcat SSH"]
    N["ntfy.sh · random topic"]
    V -->|"curl POST tailcat=&lt;address&gt;"| N
    N -->|"poll ?poll=1 every 5 s"| A
    A -->|SSH over WireGuard| V
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class N service
    class V machine
```

The default. The bootstrap POSTs `tailcat=<address>` to `https://ntfy.sh/<topic>` (8 tries with growing waits, since providers share rate-limited egress IPs). sortie polls the topic (`internal/ntfy`) and refuses a poll that carries two different addresses.

**Pros**
- No setup, no account, works with any repo visibility.
- Plain HTTPS from the VM; no credentials on either side.

**Cons**
- The topic is the only secret. Anyone who sees the prompt or the topic, and the ntfy.sh operator, can post an address; a fake address that arrives alone is accepted.
- Depends on a third-party public service and its rate limits.
