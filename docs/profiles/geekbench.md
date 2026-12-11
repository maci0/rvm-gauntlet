# Geekbench CPU benchmark

```mermaid
flowchart LR
    run["Geekbench CPU suite"] --> log["Report in session log"]
    run -->|Unlicensed| web["Public Geekbench Browser result"]
    run -->|Licensed| local["Local result · upload disabled"]
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class web service
    class run,log,local machine
```

Unlicensed runs publish results to Geekbench Browser. For licensed runs, put both `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` in a private env file:

```sh
sortie run -d --env-file=geekbench.env geekbench
```

For a public run, omit the env file. The profile needs Linux x86_64 and Python 3.9+. The bench script’s Geekbench-only mode downloads and verifies the pinned archive, then runs the CPU suite. A licensed run unlocks Geekbench and passes `--no-upload`. The unlock command briefly exposes the license in the worker's process list.

Inspect `sortie logs ID` for the final JSON report, including the binary hash, the result URL and, for licensed runs, the scores. Unlicensed Geekbench prints no scores locally: they are only on the Geekbench Browser page. A failed run exits nonzero and drops its scores. Geekbench 6.7.1 runs out of memory maps at the kernel default `vm.max_map_count` of 65530, so the profile raises it to 262144 for the run (as root or with `sudo -n`) and restores it afterwards; without either it warns and runs anyway.
