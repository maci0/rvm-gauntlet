# Live verification, 12 December 2026

The [live matrix](../testing/README.md) used the working-tree CLI and isolated state per case. Grok used a clean checkout of pushed revision `6c6ecfb` and the current smoke script.

| Case | Observed result |
| --- | --- |
| Grok with ntfy | The smoke script printed its completion marker and exited 0. Sortie saved the log and removed the session. |
| SSH to localhost | FFmpeg used Vulkan on an AMD Radeon RX 7900 XTX to scale 120 frames from 1280×720 to 640×360. It exited 0 and Sortie removed the session. NVIDIA telemetry and CUDA remain untested. |
| Antigravity with ntfy | The agent declined SSH setup. Interrupting the launch triggered rollback. The local tmux session and saved record were gone. Remote termination was not independently verified. |

GitRef requires a private origin. This checkout uses a public repository. The launcher lacked Tailscale and an external provider executable.

## Reboot recovery

A disposable Linux KVM guest launched a 90-second sleep over SSH with a 16-second TTL. The worker ran outside the guest. After reboot with persistent state, the guest reported the same session pending. Its init script ran `sortie supervisor start` and the monitor resumed. After the deadline, the monitor list, session list and worker session directory were empty.

The first image failed to install BusyBox applets before launch. The corrected image passed. The generated Linux user unit passed `systemd-analyze --user verify` and offline enable and disable checks in a temporary home. A separate [two-boot systemd test](../testing/login.md) verified automatic startup at login. The monitor cleared a seeded plan for an absent session.

## Release and integration checks

- Linux amd64 upgraded from 0.18.0 to 0.19.0 in a temporary directory. Both downloads matched the published checksums. The upgraded executable matched the 0.19.0 download byte for byte.
- On macOS arm64 the checksum-verified 0.19.0 release passed `--version`, `--help` and `schema` with isolated state.
- The [external provider fixture](../testing/provider.md) exercised real loopback SSH, workload execution, release and rollback. The [Nomad SSH fixture](../testing/nomad.md) verified mTLS, ACL enforcement, registration, batch execution and cleanup.
- [Service checks](../testing/services.md) covered PostgreSQL queries, Redis writes and reads, code-server health and Ollama model listing in isolated containers. Two Ollama launches timed out while Docker was creating containers. Both late fixtures were removed and the retry passed. Local Python environments verified JupyterLab status, Playwright server startup and a Ray task returning 42 inside a loopback-only namespace.
