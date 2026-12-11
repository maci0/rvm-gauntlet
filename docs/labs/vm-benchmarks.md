# VM limits and benchmarks

Measured 2026-12-09 with Antigravity CLI 1.5.25. Limits are account observations; capacity can vary by image.

| Backend | Concurrent environments | vCPU / RAM | Disk total / free at startup |
| --- | --- | --- | --- |
| Grok | 31 SuperGrok (3 existing + 28 probes); 10 on earlier Premium | 4 / 15.63 GiB | 253.29 / 246.23 GiB ext4 |
| Antigravity | 15 in an earlier test (`RESOURCE_EXHAUSTED`); cap not retested | 2 / 7.77 GiB | 97.87 / 84.68 GiB overlay |
| SSH | Host-dependent | Host-dependent | `sortie ssh ID 'df -h "$HOME" .'` |

On SuperGrok, Grok refused the next launch. Removing the 28 probes restored the original 3. Each running VM, including a shell session, uses one slot. On each cloud VM, the root, working directory, and temporary directory share the measured filesystem.

On 2026-12-11, an Ultra account reached 544 concurrent Grok agents, including five existing VMs. Sortie verified SSH on 519 VMs with distinct tailcat addresses. The test used detached shell profiles, keepalive polling and batched address lookups. The operator stopped the test before Grok refused a launch. The Ultra cap remains unknown. Grok publishes Ultra's shared weekly model allowance, but gives no concurrent VM count. [Grok Build plans](https://docs.grok.com/build/agents-window/models-and-pricing#plans)

Antigravity's agent refused tailcat before SSH could connect. Managed commands worked through `agy --remote-agent`; **Overview > Terminal** gives an interactive shell. [Antigravity Kubernetes trial](antigravity-kubernetes.md) · [Launch diagnostics](../provenance.md) · [Remote Agents](https://antigravity.google/docs/remote-agents/#interactive-terminal) · [Antigravity SSH](https://antigravity.google/docs/ssh/).

## Results

Three fresh Linux x86_64 VMs per provider, one pass each; arithmetic means. Each metric is one sample, and no run was made against itself, so the noise floor is unknown: treat a difference smaller than a rerun on the same VM as unmeasured, not as a provider difference. SHA-256 processed 512 MiB per thread (the all-vCPU row aggregates 4 Grok against 2 Antigravity vCPUs, so it compares machines, not cores); memory copied 64 MiB 64 times. Disk used a 256 MiB temporary file with 1 MiB direct I/O, a write sync, and 4,096 seeded random reads at QD1. HTTPS downloaded the same 20,873,516-byte GitHub release binary each time (HTTP 200); a response that is not HTTP 200 or not exactly 20,873,516 bytes is recorded as an error, never as a rate. That rate covers connect, TLS and the body, so it reads a fetch, not link bandwidth. Storage caches, location, and load can affect results, and no run above records its CPU model; the `bench` report now names the CPU model, the load average before and after its timed steps, the machine's busy and stolen CPU-seconds across them (a load average moves over a minute, far slower than these steps), the `python3` version, the SHA-256 implementation (`_hashlib` OpenSSL, `_sha256` CPython) and, for its HTTPS rows, the `curl` version with its TLS and HTTP libraries, so a rerun is what compares chips. The rows above predate those fields: a SHA-256 row does not say whether `_hashlib` or CPython's own `_sha256` ran, nor does an HTTPS row name the curl that fetched it, and both change a rate, so re-run before reading one as a chip difference.

| Metric | Grok 1 | Grok 2 | Grok 3 | Grok mean | Antigravity 1 | Antigravity 2 | Antigravity 3 | Antigravity mean |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| SHA-256, one thread (MiB/s) | 1748.32 | 1835.77 | 1835.29 | 1806.46 | 313.01 | 299.39 | 311.65 | 308.02 |
| SHA-256, all vCPUs (MiB/s) | 6280.87 | 6923.97 | 6228.77 | 6477.87 | 617.19 | 570.02 | 606.30 | 597.84 |
| Memory copy (MiB/s) | 14558.35 | 16176.75 | 15660.10 | 15465.07 | 4478.88 | 4556.43 | 4435.31 | 4490.21 |
| Sequential direct write + sync (MiB/s) | 1429.17 | 1486.40 | 1334.46 | 1416.68 | 292.14 | 331.52 | 308.36 | 310.67 |
| Sequential direct read (MiB/s) | 1828.54 | 2246.77 | 1930.43 | 2001.91 | 678.96 | 719.58 | 727.88 | 708.81 |
| 4 KiB random direct read, QD1 (IOPS) | 51402.12 | 87644.46 | 51220.21 | 63422.26 | 1448.32 | 1485.38 | 1520.89 | 1484.86 |
| 4 KiB random direct read, mean (µs/op) | 19.45 | 11.41 | 19.52 | 16.79 | 690.46 | 673.23 | 657.51 | 673.73 |
| HTTPS download (bytes/s) | 67454034 | 80863102 | 89772385 | 79363174 | 40369308 | 37544455 | 49768286 | 42560683 |
| HTTPS time to first byte (s) | 0.229101 | 0.184104 | 0.152714 | 0.188640 | 0.355172 | 0.338126 | 0.253540 | 0.315613 |
| HTTPS total time (s) | 0.309448 | 0.258134 | 0.232516 | 0.266699 | 0.517064 | 0.555968 | 0.419414 | 0.497482 |

## Reproduce

The `bench` profile runs the same workloads and sizes and ends with one JSON line of results, which carries the resolved sizes (`workload`), the profile's SHA-256 (`script_sha256`), the UTC time it started (`started_utc`), the steps it skipped (`skipped`), the steps that failed (`errors`, whose partial numbers are dropped, so every metric belongs to a step that completed) and `~`-collapsed paths, so a shared report names the code, sizes and date behind it without the login user, and `https_bytes` is the pinned 20,873,516:

```sh
sortie up --profile=bench --detach
sortie logs      # follow until the JSON line, then Ctrl-C
sortie rm        # keeps the log as logs/ID.log in the state dir
```

`--env-file` takes `BENCH_SCALE=small` for tiny sizes (not comparable; the report's `scale` and `workload` name what ran), `BENCH_SKIP_NET=1` to skip the HTTPS download (`skipped` names it), and `GEEKBENCH=6` to add the Geekbench 6 CPU result (`geekbench.binary_sha256` names the bytes behind the score, `geekbench.cpu_window_s` the busy and stolen CPU-seconds across that run, and a run that exits non-zero keeps its error and no score).

On Antigravity, where the agent refuses SSH, run `internal/remote/profile_bench.py` with `python3 -u` in the managed terminal.

See [k0s on Grok VMs](grok-tailscale-kubernetes.md) for private networking.
