# VM benchmarks

```mermaid
flowchart LR
    A["Benchmark worker"]
    B["Timed workloads"]
    C["JSON report"]
    A -->|run CPU, memory, disk and HTTPS tests| B
    B -->|record metrics and errors| C
```

```sh
sortie up --profile=bench --detach
```

On Linux x86_64 with Python 3.9+ and curl, the worker measures CPU hashing, memory copies, disk I/O and an HTTPS download. Sortie captures progress and the final JSON report in the run log. Use `sortie wait ID` for the exit status and `sortie logs ID` for results. Failed steps appear in `errors` and make the run exit nonzero.

Default workloads use `BENCH_SCALE=full`. In an optional env file, set `BENCH_SCALE=small` for a smoke test or `BENCH_SKIP_NET=1` to skip HTTPS. Compare full runs with the same workload sizes. Set `GEEKBENCH=6` to include the [Geekbench CPU test and its upload policy](geekbench.md). [Workload sizes and measured results](../labs/vm-benchmarks.md)
