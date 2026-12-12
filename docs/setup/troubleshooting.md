# Troubleshooting Sortie

Start with the last error and the session ID, if one was printed. Check which stage failed before retrying a launch.

| Symptom | What to check |
| --- | --- |
| The launch uses an unexpected backend, host or provider | Run `sortie config validate` and `sortie context show`. Compare the saved settings with your launch flags and the `SORTIE_BACKEND`, `SORTIE_HOST` and `SORTIE_PROVIDER` environment variables. See [configuration precedence](README.md#backend-contexts). |
| SSH reports that it needs `--host` or has no usable key | Use the real endpoint in `--host=[user@]host[:port]`. Check `SORTIE_SSH_KEY` or the keys available through `ssh-add -l`. The server must authorize the matching public key. See [SSH setup](../backend/ssh.md). |
| SSH refuses the host key | Verify the server fingerprint through a trusted channel and record the verified key in `~/.ssh/known_hosts` for the endpoint and port Sortie uses. See [SSH setup](../backend/ssh.md). |
| The external provider executable is missing | Check that `sortie-provider-NAME` is executable and on the launcher's `PATH`. Use the same `NAME` in `sortie doctor --backend=provider --provider=NAME --profile=shell`. See [external providers](../backend/provider.md). |
| A cloud launch stalls waiting for an address | Check provider provisioning and bootstrap output, then the selected [rendezvous channel](../rendezvous/README.md#if-launch-stalls). Run `sortie ps` before retrying so you can identify any session the first attempt left behind. |
| A profile starts and exits or a session becomes unreachable | Run `sortie inspect ID` to confirm the target. Read `sortie logs ID` while the worker is reachable and `sortie logs --saved ID` if a copy exists locally. See [recovery](../recovery.md#first-steps) before removing the session. |

## Walk through an SSH preflight

The capture uses a local build in a temporary home with no Sortie config, SSH key or configured host. Run these commands to check your own environment. With no configured SSH endpoint, this preflight stops before connecting to a server.

```sh
sortie config validate
sortie doctor --backend=ssh --profile=shell
```

![Terminal capture of Sortie config validation and an SSH preflight with a missing key and host.](../assets/terminal/ssh-preflight.svg)

1. **Read the config result.** The sample uses built-in defaults. A valid config can still lack the settings needed for a particular backend.
2. **Read each failed check.** Git and the local directories pass. The SSH key and backend checks fail, so `doctor` exits 1.
3. **Check your intended endpoint.** Once you have the key and verified host entry, run `sortie doctor --backend=ssh --host=user@worker --profile=shell` with your actual endpoint. Sortie then probes the server. See [diagnostics](diagnostics.md) for the scope of that probe.
