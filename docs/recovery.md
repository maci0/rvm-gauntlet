# Recovery

Local state is the only durable state rvm-gauntlet owns; there is no
database, queue, or object store to back up. What exists, and what
survives what:

| State | Where | Durability |
|---|---|---|
| Session records (agent id, tailcat/SSH address, deploy-key id) | `$XDG_STATE_HOME/rvm-gauntlet/*.json` | Written via temp + `fsync` + rename/link + directory `fsync` (`internal/session`); a power loss cannot ack a session then lose it |
| Saved run logs | `logs/ID.log` beside them | fsynced in `rm` drain before the machine is wiped |
| Dropped-work evidence | `logs/ID.dropped` | fsynced list of shas `rm --force` destroyed; survives the session file |
| Release binary cache | user cache dir | Disposable; re-downloaded and re-verified on demand |
| Remote checkout + unpushed commits | `~/.rvm/ID/` on the machine | Not backed up. Copy out with `pull` before `rm`; plain `rm` refuses to wipe work found nowhere else, `rm --force` records it in `ID.dropped` then wipes |
| Microagent config, deploy key | `~/.rvm/ID/` on the machine | Uploaded per session; the local originals are the backup. The deploy key's GitHub registration dies with `rm`/rollback only |

Disasters:

- **Laptop/local disk loss.** RPO is everything not yet `pull`ed or
  pushed: remote-only commits die with the session records that could
  reach them. Back up the state dir with your normal home backup;
  nothing restores a live cloud VM from it (the tailcat address is only
  useful while the agent holds its turn open).
- **Corrupt session file.** `Load` rejects it (unknown fields, id
  mismatch, trailing data) and `List` fails closed rather than guessing
  — `ls`/`rm --all` report it instead of acting on a half-understood
  run. Fix or delete the one `*.json` file by hand; the machine is then
  unreachable by id, so release it in the provider dashboard and delete
  its deploy key (`gh api repos/OWNER/REPO/keys`) yourself.
- **Bad deploy / rollback.** There is no schema to migrate: the session
  JSON contract is additive (`omitempty` only, never renamed/removed),
  so an older binary still loads newer files missing new keys.
- **Malicious/fat-finger deletion.** `rm --force` is the
  mass-destruction path: it skips the unpushed-work refusal. It still
  records dropped shas first (above) and accepts no confirmation
  prompt, so treat `--force --all` as `rm -rf` of every session's
  remote checkout. The same GitHub token deletes data (deploy keys)
  and protection (the key itself); the saved logs/`ID.dropped` files
  are the only same-credential survivors.

Known gaps: no point-in-time recovery of remote-only work (GitHub
history is the PITR for pushed branches); `update` replaces the binary
atomically but keeps no copy of the previous one — recovery from a bad
release is a fresh download of the prior tag; backup of the state dir
itself is the operator's existing home backup, not scheduled here.
