# Paseo Bun

Run the native [maci0/paseo-bun CLI](https://github.com/maci0/paseo-bun/releases/latest) on Linux x86_64. The profile needs curl, sha256sum and tar. Every launch and restart resolves the latest stable release and reads its SHA-256 file from GitHub. A failed lookup stops the launch. It verifies each new archive and caches the distribution by version and digest under `~/.sortie/paseo-bun`. Install agent tools separately.

```sh
sortie run -d --keep --name desk paseo
sortie logs desk --follow=false
sortie port desk 7676:6767
```

Keep the tunnel open. In another terminal, run `paseo-bun --host 127.0.0.1:7676 ls`. Treat access to either loopback port as shell access. Use a trusted machine. Relay is disabled. To run multiple instances on one host, set a distinct `PASEO_PORT` in each env file and adjust the remote port above.

No positional arguments. Leave `--workdir` unset for session isolation. The foreground daemon uses a session-local `paseo-home`. Restart preserves it. Save any history you need before releasing the VM.

If the CLI reports HTTP 503 through a configured proxy, retry the local command with proxy variables unset for that process.

## Check and restart

`sortie logs --follow=false --tail 30 desk` shows the resolved release and startup errors. Use `sortie restart desk` to resolve the latest release again on a reachable VM. Reconnect the CLI after the listener returns. The example uses `--keep` so a daemon exit leaves the cloud VM available for diagnosis. Use `sortie rm desk` to remove the session.
