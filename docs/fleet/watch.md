# Create and watch a Compose service

Run `sortie compose init` to create `sortie.yaml`. At a terminal, init prompts for the service, profile and backend. Press Enter to accept the displayed value. The SSH backend also prompts for a host. With redirected input or JSON output, init uses the supplied options and defaults.

```sh
sortie compose init
sortie compose --file workers.yaml init --non-interactive --service build --profile shell --backend ssh --host builder.example
sortie compose --file workers.yaml config
```

The defaults are service `worker`, profile `shell` and backend `grok`. Init validates the service locally and preserves any existing manifest at the destination.

## Sync files to existing replicas

```sh
sortie compose watch worker ./src '~/src'
sortie compose --file workers.yaml watch --interval 5s build ./src '~/src'
sortie -o json compose watch --once worker ./src '~/src'
```

Watch reads the manifest at startup and selects the current SSH-addressable sessions for the service on each pass. It requires at least one such session. It checks the source immediately, then waits two seconds between passes by default. Stop it with Ctrl-C. Use `--once` to run a single pass. Local paths resolve from the invoking directory.

Watch uses the same [checksum sync](sync.md) as `sortie sync`. Each pass compares file contents and owner execute permission. Changed files are uploaded and verified individually. Local deletions leave the remote copies in place. A failed pass reports the affected sessions and ends the watch. Run it again to resume syncing. Watch only transfers files. Apply manifest changes and restart workloads separately.

With `-o json`, each reported pass emits a Compose `results` object. Continuous watch reports transfers and failures. A single pass also reports replicas with zero uploads.
