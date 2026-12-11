# Gauntlet review

```mermaid
flowchart LR
    A["Local branch and config"]
    B["Remote checkout"]
    C["Gauntlet review"]
    D["Fetched changes"]
    A -->|prepare over SSH| B
    B -->|run in tmux| C
    C -->|sortie pull| D
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A,D localTool
    class B,C machine
```

From a clean, pushed GitHub branch, run:

```sh
sortie doctor --profile=gauntlet
sortie up --profile=gauntlet --keep --detach
```

Gauntlet is the default profile. Sortie prepares a remote checkout of your branch, uploads the microagent configuration, deploy key and any `--env-file` over SSH, and runs Gauntlet in tmux with the env file's `NAME=VALUE` lines (such as `OTEL_EXPORTER_OTLP_ENDPOINT`) in its environment. Arguments after `--` go to Gauntlet. The launcher needs a GitHub token, Git author identity and microagent configuration. [Local setup](../../README.md#install)

Use the printed session ID with `sortie logs ID` and `sortie wait ID`. With `--keep`, the cloud VM stays available for `sortie pull ID` to fetch commits and uncommitted work. Inspect the fetched refs before removing the session with `sortie rm ID`.
