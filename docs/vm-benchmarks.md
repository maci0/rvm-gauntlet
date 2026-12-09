# VM limits and benchmarks

Measured 2026-12-09 with rvm-gauntlet 0.12.0 and Antigravity CLI 1.5.25. Limits are account observations, and capacity can vary by image.

| Backend | Concurrent environments | vCPU / RAM | Disk total / free at startup |
| --- | --- | --- | --- |
| Grok | 31 SuperGrok (3 existing + 28 probes); 10 on earlier Premium | 4 / 15.63 GiB | 253.29 / 246.23 GiB ext4 |
| Antigravity | 15 in an earlier test (`RESOURCE_EXHAUSTED`); cap not retested | 2 / 7.77 GiB | 97.87 / 84.68 GiB overlay |
| SSH | Host-dependent | Host-dependent | `rvm-gauntlet ssh ID 'df -h "$HOME" .'` |

Grok refused the next launch. Removing the 28 probes restored the original count of 3. VM-only mode consumes one slot. The disk measurements cover the same filesystem at the root, working directory, and temporary directory on each cloud VM.

Antigravity's agent refused tailcat before SSH could connect. Managed commands worked through `agy --remote-agent`, and **Overview > Terminal** provides an interactive shell. [Antigravity Kubernetes trial](antigravity-kubernetes.md) · [Launch diagnostics](provenance.md) · [Remote Agents](https://antigravity.google/docs/remote-agents/#interactive-terminal) · [Antigravity SSH](https://antigravity.google/docs/ssh/).

## Results

Three fresh Linux x86_64 VMs per provider, one pass per VM. Means are arithmetic. SHA-256 processed 512 MiB per thread; memory copied 64 MiB 64 times. Disk used a 256 MiB temporary file with 1 MiB direct I/O, a write sync, and 4,096 seeded random reads at QD1. HTTPS downloaded the same 20,873,516-byte GitHub release binary each time (HTTP 200). Storage caches, location, and load can affect results.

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

<details>
<summary>Reproduce the benchmark</summary>

Run on a fresh VM with Python 3.9+ and curl. Use SSH for Grok or the managed terminal for Antigravity.

```bash
python3 -u - <<'RVM_BENCH'
import concurrent.futures
import hashlib
import mmap
import os
import random
import subprocess
import tempfile
import time

MiB = 1024 * 1024
cpus = len(os.sched_getaffinity(0))
print("BENCH_START", flush=True)
subprocess.run(["df", "-B1", "-T", "/", os.getcwd(), "/var/tmp"], check=True)
subprocess.run(["uname", "-sm"], check=True)
print("CPUS", cpus)
with open("/proc/meminfo") as f:
    print(f.readline().strip())

block = b"\xa5" * (4 * MiB)
def hash_512_mib(_):
    digest = hashlib.sha256()
    for _ in range(128):
        digest.update(block)
    return digest.digest()

t = time.perf_counter()
hash_512_mib(0)
print(f"CPU_1_MiBps {512 / (time.perf_counter() - t):.2f}")
t = time.perf_counter()
with concurrent.futures.ThreadPoolExecutor(max_workers=cpus) as pool:
    list(pool.map(hash_512_mib, range(cpus)))
print(f"CPU_ALL_MiBps {512 * cpus / (time.perf_counter() - t):.2f}")

src = bytearray(b"\x5a") * (64 * MiB)
dst = bytearray(src)
t = time.perf_counter()
for _ in range(64):
    dst[:] = src
print(f"MEM_COPY_MiBps {4096 / (time.perf_counter() - t):.2f}")

try:
    with tempfile.TemporaryDirectory(dir="/var/tmp") as tmp, mmap.mmap(-1, MiB) as buffer:
        buffer[:] = random.Random(42).randbytes(MiB)
        fd = os.open(tmp + "/sample", os.O_CREAT | os.O_RDWR | os.O_DIRECT, 0o600)
        try:
            t = time.perf_counter()
            for _ in range(256):
                assert os.write(fd, buffer) == MiB
            os.fdatasync(fd)
            print(f"DISK_WRITE_MiBps {256 / (time.perf_counter() - t):.2f}")
            os.lseek(fd, 0, os.SEEK_SET)
            t = time.perf_counter()
            for _ in range(256):
                assert os.readv(fd, [buffer]) == MiB
            print(f"DISK_READ_MiBps {256 / (time.perf_counter() - t):.2f}")
            offsets = random.Random(42).sample(range(65536), 4096)
            with memoryview(buffer)[:4096] as small:
                t = time.perf_counter()
                for offset in offsets:
                    assert os.preadv(fd, [small], offset * 4096) == 4096
                elapsed = time.perf_counter() - t
            print(f"DISK_4KiB_QD1_IOPS {4096 / elapsed:.2f}")
            print(f"DISK_4KiB_QD1_US {elapsed * 1e6 / 4096:.2f}")
        finally:
            os.close(fd)
except OSError as err:
    print(f"DISK_ERROR {err}")

subprocess.run([
    "curl", "-qfsSL", "--max-time", "45", "-o", "/dev/null", "-w",
    "HTTPS code=%{http_code} bytes=%{size_download} Bps=%{speed_download} first_byte_s=%{time_starttransfer} total_s=%{time_total}\\n",
    "https://github.com/maci0/rvm-gauntlet/releases/download/v0.12.0/rvm-gauntlet_0.12.0_linux_amd64",
], check=False)
print("BENCH_END", flush=True)
RVM_BENCH
```

</details>

See [Kubernetes worker experiments](k3s-overlay.md) for private networking.
