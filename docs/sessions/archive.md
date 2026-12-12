# Artifact archives

```sh
sortie archive save worker
sortie archive ls
sortie archive prune --older-than 168h
sortie archive prune --older-than 168h --yes
```

`archive save ID` copies a reachable session’s `artifacts/` over SSH. Each save prints the path of a separate private tar in the active Sortie state directory’s `archive/`. The tar holds files under `data/artifacts/` and a Sortie retention record. Failed transfers publish nothing. Save needed artifacts before releasing the machine.

`archive ls` includes snapshots of removed sessions. The UTC save date records local snapshot time, independent of remote timestamps.

`archive prune --older-than DUR` previews the snapshots saved strictly before the cutoff. Use a positive Go duration such as `48h` and add `--yes` to delete the listed snapshots. Pruning only considers recognized snapshot files directly inside `archive/`. It leaves user-selected export destinations, session records, and remote files alone.

For structured output, use a command such as `sortie -o json archive ls`. The result contains `action`, `dry_run`, and `items`. Each item contains the session `id`, local `path`, UTC `saved_at`, and archive size in `bytes`.
