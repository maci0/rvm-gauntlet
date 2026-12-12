# Nomad GPU scheduling on spark1

Verified over SSH on 2026-12-12 with Linux arm64, an NVIDIA GB10, NVIDIA driver
580.196.07, and Nomad 2.1.1. Each run used a temporary, unprivileged Nomad
server and client bound to loopback. The only task was
a read-only `/usr/bin/nvidia-smi` query via `raw_exec`. It ran no GPU
compute and allocated no GPU memory. The vLLM container was left alone.

## Stock NVIDIA plugin

- [1.0.0](https://releases.hashicorp.com/nomad-device-nvidia/1.0.0/) publishes
  a Linux arm64 archive. The checksum-verified binary loaded, but
  `DeviceInfoByIndex()` returned `nvml: Not Supported`.
- [1.1.0](https://releases.hashicorp.com/nomad-device-nvidia/1.1.0/) publishes
  only Linux amd64. The Linux arm64 build from the official
  [v1.1.0 source](https://github.com/hashicorp/nomad-device-nvidia/tree/v1.1.0)
  loaded, but fingerprinting failed because NVML reported that device memory
  info was unsupported. Nomad reported `missing devices` and placed no
  allocation with either stock plugin.

The source checkout matched the official tag and GitHub commit
`e0db224e1a77c40fc48a402b2ce275ed8cb88ebf` and passed `git fsck --strict`.
The upstream commit is unsigned. The Nomad archive matched Sortie's pinned
SHA-256, and each locally built plugin's SHA-256 matched after SSH transfer.

## Placement by detected metadata

A separate cluster published the GPU name and UUID returned by the host's
read-only query as `meta.gpu_name` and `meta.gpu_uuid`. The task group
required equality on both fields. The task exited 0 and reported the same
GB10 UUID. The job requested no device and the allocation listed zero
assigned devices.

## Experimental device assignment

Apply [gb10.patch](../../scripts/e2e-nomad/gb10.patch) in a temporary checkout
of the official 1.1.0 commit, then build with an arm64 cross compiler.

```sh
test "$(git rev-parse HEAD)" = e0db224e1a77c40fc48a402b2ce275ed8cb88ebf || exit 1
git apply --index --unidiff-zero /absolute/path/to/sortie/scripts/e2e-nomad/gb10.patch
GOOS=linux GOARCH=arm64 CGO_ENABLED=1 CC=aarch64-linux-gnu-gcc \
  go build -mod=readonly -trimpath -o /absolute/path/to/temp/plugins/nomad-device-nvidia ./cmd
```

The patch leaves the device memory, BAR1 memory, and memory clock fingerprint
fields nil only when the respective NVML call returns `ERROR_NOT_SUPPORTED`.
Nomad omits those attributes. The patch preserves other error handling and
the plugin's existing identity and health reporting.

The patched plugin advertised the real GB10 UUID as healthy. A batch job
requesting one `nvidia/gpu` completed with exit code 0. The allocation's
assigned device UUID matched both the node fingerprint and the task output.

The health flag is the upstream plugin's default for fingerprinted devices.
The test verified device assignment within the temporary cluster. `raw_exec`
uses host device access, so the result provides no evidence of device access
isolation or exclusive access relative to vLLM.

### Experimental device statistics

The stats path keeps measurements from successful NVML calls, skips optional
metrics when NVML returns `ERROR_NOT_SUPPORTED`, and propagates other errors.
Unsupported metrics are absent from the API, including the memory summary
when framebuffer usage or capacity is unavailable. Real zero readings are
preserved. Power draw is converted from milliwatts to whole watts and
reported without a maximum-power denominator.

The [Nomad client stats API](https://developer.hashicorp.com/nomad/api-docs/client#read-stats)
returned these GB10 values in `DeviceStats` at 08:48:04 UTC. Its device key
matched the fingerprint and the assigned device.

| API metric | Value |
| --- | ---: |
| Temperature | 48 °C |
| Power usage | 13 W |
| GPU utilization | 0% |
| Memory utilization (bandwidth) | 0% |
| Encoder utilization | 0% |
| Decoder utilization | 0% |

Framebuffer memory state, BAR1 buffer state, and the three ECC counters were
absent. The scheduled read-only query exited 0 and reported 48 °C, 13.26 W,
and 0% GPU utilization. The patched upstream `go test -mod=readonly ./...`
suite passed.

The agents were stopped and temporary binaries, configurations, and state
were removed. No persistent plugin installation or host setup changes were
needed.
