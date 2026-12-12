# Antigravity remote agent

```mermaid
flowchart LR
    A["Sortie"]
    B["Local agy TUI"]
    C["Remote agent"]
    D["SSH endpoint"]
    A -->|start in tmux| B
    B -->|request VM| C
    C -->|requires tailcat setup| D
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A,B localTool
    class C service
    class D machine
```

```sh
sortie run --backend=agy shell
```

Sign in to Antigravity and install the `agy` CLI and tmux locally. Sortie drives the remote-agent TUI in a detached local tmux session. It asks the agent to start tailcat with your public key and publish its address through ntfy (`--rendezvous=gitref` pushes it to a ref in your private repository instead; see [rendezvous](../rendezvous/README.md)). SSH setup must finish before a profile can run.

In the recorded trial, Antigravity provisioned the VM but the agent declined SSH setup. Read the reply with `/resume`. Release closes the local CLI. The remote agent ends its turn when it sees the release marker or its orphan timeout. End a held conversation manually with `/resume` and F4. [Trial results and terminal access](../labs/antigravity-kubernetes.md)
