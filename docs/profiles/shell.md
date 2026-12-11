# Interactive shell

```mermaid
flowchart LR
    A["sortie run shell"]
    B["Machine"]
    C["Interactive shell"]
    A -->|select backend| B
    B -->|connect over SSH| C
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class B,C machine
```

```sh
sortie run shell
```

Sortie obtains the machine from the selected backend and opens an SSH shell. The profile starts no background workload and produces no run log or exit marker. Use `-d` (`--detach`) to provision without attaching, then `sortie ssh ID` to reconnect or `sortie ssh ID hostname` to run one command.

Exiting the shell leaves the session available. For a detached Grok VM, use the [keepalive](../backend/grok.md). Copy out needed files before releasing a cloud shell with `sortie rm --force ID`.
