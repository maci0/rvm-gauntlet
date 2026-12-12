# VM benchmarks

![The worker times CPU, memory, disk and HTTPS tests, logs metrics and errors as JSON, and serves the log over SSH.](../assets/diagrams/profiles-bench.svg)

```sh
BENCH_SCALE=small BENCH_SKIP_NET=1 sortie run -d --keep --name smoke -e BENCH_SCALE -e BENCH_SKIP_NET bench
sortie wait smoke
sortie logs --follow=false --tail 1 smoke
```

On Linux x86_64 with Python 3.9+ and curl, the worker measures CPU hashing, memory copies, disk I/O and an HTTPS download. Sortie captures progress and the final JSON report in the run log. Use `sortie wait ID` for the exit status and `sortie logs ID` for results. Failed steps populate `errors` and cause a nonzero exit.

The default is `BENCH_SCALE=full`. An optional env file accepts `BENCH_SCALE=small` for a smoke test or `BENCH_SKIP_NET=1` to skip HTTPS. Set `GEEKBENCH=6` to include the [Geekbench CPU test and its upload policy](geekbench.md). [Workload sizes and measured results](../labs/vm-benchmarks.md)

Use `sortie run -d --keep bench` for the full workload. Use the small run to check the launch path. Compare timings only across identical workload sizes. For a failed run, read the full log with `sortie logs --follow=false smoke`. Check the report’s `errors` field before accepting results. After collecting the report, remove the named test with `sortie rm smoke`.
