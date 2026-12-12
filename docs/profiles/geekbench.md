# Geekbench CPU benchmark

![The CPU suite writes a session report. Unlicensed runs publish to Geekbench Browser. Licensed runs keep results local.](../assets/diagrams/profiles-geekbench.svg)

Unlicensed runs publish results to Geekbench Browser. For licensed runs, put both `GEEKBENCH_LICENSE_EMAIL` and `GEEKBENCH_KEY` in a private env file:

```sh
sortie run -d --keep --name cpu --env-file=geekbench.env geekbench
sortie wait cpu
sortie logs --follow=false cpu
```

For a public run, omit the env file. The profile needs Linux x86_64 and Python 3.9+. The bench script’s Geekbench-only mode downloads and verifies the pinned archive, then runs the CPU suite. A licensed run unlocks Geekbench and passes `--no-upload`. The unlock command briefly exposes the license in the worker's process list.

Inspect `sortie logs ID` for the final JSON report, including the binary hash, the result URL and, for licensed runs, the scores. Unlicensed scores appear only on Geekbench Browser. A failed run exits nonzero and drops its scores. Geekbench 6.7.1 runs out of memory maps at the kernel default `vm.max_map_count` of 65530, so the profile raises it to 262144 for the run (as root or with `sudo -n`) and restores it afterwards; without either it warns and runs anyway.

After saving the report, run `sortie rm cpu`. For a local smoke test without publishing a Geekbench result, use the [bench profile](bench.md) with `GEEKBENCH` unset.
