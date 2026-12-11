# Existing SSH server

```mermaid
flowchart LR
    A["Sortie"]
    B["Existing SSH server"]
    C["Profile"]
    A -->|verify host key and connect| B
    B -->|run as login user| C
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class B,C machine
```

```sh
sortie up --backend=ssh --host=user@buildbox:22 --profile=shell
```

Authorize the launcher's public key and record the verified server key in `~/.ssh/known_hosts`. Provide bash, git, tmux, curl and either sha256sum or shasum on the server. Zig projects also need jq and xz.

Sortie connects directly to the specified TCP endpoint using the configured file key or ssh-agent. The default port is 22 and the default user is the local username. Machine status comes from an SSH probe. Profiles run under the login account. Removing a session cleans up its work and leaves the server running.
