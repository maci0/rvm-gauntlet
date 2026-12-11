# Custom script

```mermaid
flowchart LR
    A["Local script and env file"]
    B["Session directory"]
    C["Script in tmux"]
    D["Run log and exit code"]
    A -->|upload over SSH| B
    B -->|execute with arguments| C
    C -->|capture output| D
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class B,C,D machine
```

Create a script with a shebang for an interpreter installed on the worker:

```sh
cat > report.sh <<'SCRIPT'
#!/bin/sh
printf 'Host %s, job %s\n' "$(hostname)" "$1"
SCRIPT
sortie run -d ./report.sh nightly
```

Sortie uploads the script over SSH and runs it from the session directory in tmux. Arguments after the script path reach the script as separate arguments. `sortie logs ID` shows stdout and stderr. `sortie wait ID` returns the script's exit status.

Pass environment variables with `--env-file=PATH` using literal `NAME=VALUE` lines, or with `-e NAME` to copy `NAME` from your environment. Each input file must be regular, at most 1 MiB, with no final symlink. Use `--image=REF` to run the script in a Docker container with the session directory mounted, privileged mode and host networking.
