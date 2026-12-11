# Geekbench CPU benchmark

```mermaid
flowchart LR
    run["Geekbench CPU suite"] --> log["Scores in session log"]
    run -->|Unlicensed| web["Public Geekbench Browser result"]
    run -->|Licensed| local["Local result · upload disabled"]
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class web service
    class run,log,local machine
```

An unlicensed run uploads its result publicly to Geekbench Browser. To run with a license, put both `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` in a private env file:

```sh
sortie up --profile=geekbench --env-file=geekbench.env --detach
```

For a public run, omit the env file. The profile needs Linux x86_64 and Python 3.9+. It uses the bench script's Geekbench-only mode, downloads and verifies the pinned Geekbench archive, and runs the CPU suite. A licensed run unlocks Geekbench and passes `--no-upload`. The unlock command briefly exposes the license in the worker's process list.

Inspect `sortie logs ID` for the final JSON report, including the binary hash and scores. A failed run exits nonzero and drops its scores.
