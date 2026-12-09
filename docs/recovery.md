# Recovery

Local state is the only durable state sortie owns; there is no
database, queue, or object store to back up. What exists, and what
survives what:

| State | Where | Durability |
|---|---|---|
| Session records (agent id, tailcat/SSH address, deploy-key id) | `$XDG_STATE_HOME/sortie/*.json` | Written via temp + `fsync` + rename/link + directory `fsync` (`internal/session`); a power loss cannot ack a session then lose it |
| Saved run logs | `logs/ID.log` beside them | Salvaged by `rm` to a temp in `logs/`, fsynced and renamed over `ID.log` with a directory `fsync` before the machine is wiped; creating `logs/` also fsyncs each newly created ancestor, so the first-ever `rm` cannot roll back to no-`logs/` after the wipe; a failed or empty transfer never truncates a previously saved log |
| Dropped-work evidence | `logs/ID.dropped` | Fsynced list of shas `rm --force` destroyed, including an unreachable-machine forget (ssh and cloud alike, and a cloud agent launched whose address never arrived), and a failed work check, recorded as `unreachable:`/`unchecked:` lines naming no shas; survives the session file |
| Release binary cache | user cache dir | Disposable; downloaded to a temp, fsynced, checksum-verified, then renamed with a directory `fsync` whose failure surfaces (not best-effort, `textbound.SyncDir`, `internal/github/github.go` fetchRelease) and re-verified by hash on every fetch; re-downloaded on demand |
| Remote checkout + unpushed commits | `~/.sortie/ID/` on the machine | Not backed up. Copy out with `pull` before `rm` (the bundle temp is fsynced before the local fetch, and the fetched pack/objects and ref files are fsynced after it, so a power loss cannot ack the pull then lose the only copy); plain `rm` refuses to wipe work found nowhere else, `rm --force` records it in `ID.dropped` then wipes |
| Script profile run (`run.log`, `exit-code`, uploaded `env` file) | `~/.sortie/ID/` on the machine | Not backed up. `rm` saves `run.log` to `logs/ID.log` like a gauntlet log, stops the profile (SIGTERM to the PID in `profile.pid`, and `docker rm -f` of an `--image` container), then wipes the directory, the `env` file included; there is no checkout, so no unpushed-work check. Whatever the profile wrote elsewhere on the machine (a cluster join, `/var/lib` data) is the profile's to clean up |
| Pulled work (after `pull`) | local repo objects + `refs/remotes/sortie-ID/*` (branch heads, plus `wip` for the uncommitted snapshot) | Each `pull` mirrors the machine: a branch or `wip` the machine no longer has is deleted from that namespace too. The salvage copy `rm`'s work check relies on: once `pull` returns, the objects and refs are fsynced in the local repo's own store (git fetch itself syncs nothing) and survive loss of the machine and of the session file. They are not separate files to back up (they ride the repo backup like any other local history), but the ref is the only name for machine-only commits: back up the whole repo including `.git`; loss of `.git` alone loses them even though `ID.dropped` still names their shas, and a restored repo without `.git` history cannot be salvaged from those shas |
| Microagent config | local original (named by `MICROAGENT_CONFIG`) + `~/.sortie/ID/microagent.toml` on the machine | Uploaded per session; the local file is the backup and re-uploads on a fresh launch |
| Deploy key (per-session ed25519 private key) | `~/.sortie/ID/deploy_key` on the machine only | **No local copy exists.** Generated in memory at launch, uploaded over SSH, never written to the local disk. Loss of the machine (or `rm` wipe) destroys the only copy, which is acceptable because the key is disposable: a fresh launch mints a new pair and a new GitHub registration (`rm`/rollback delete the old registration by id/title) |
| agy CLI log (refusal/failure evidence for `agy` sessions) | `$XDG_CACHE_HOME/sortie/agy/ID.log` (user cache dir; `~/.cache/...` fallback) | Disposable cache, not in the state dir: lost with the cache dir (Status degrades to Unknown for a still-live tmux session, never Running) and removed by a successful `agy` Release. A failed Release keeps it: it is the only record of why the agent refused/failed |
| Cloud-prompt tailcat state (`tc.private.json`, `posted` marker, `tc.pid`) | `/tmp/sortie-tailcat-XXXXXX/` on the cloud VM | Ephemeral by design: the fixed-region key (synced right after `genkey`, so a VM crash cannot roll it back to absent and mint a fresh address under the recorded one) keeps the tailcat address stable across server restarts on that VM only. It does not survive VM recycling, and no backup restores a live cloud VM from it (see Laptop loss) |
| agy trust entries | `~/.gemini/antigravity-cli/settings.json` | Written by this tool (fsynced temp+rename) but owned by agy; re-created on the next launch if lost. Not part of this tool's state to back up |

RPO/RTO for this tool (there is no backup job of its own to schedule):

- **RPO, local state:** zero for acked session records: every save is
  fsynced (data plus directory; a first save that creates the store dir
  also fsyncs each newly created ancestor) before the operation it
  enables proceeds, so power loss cannot acknowledge a session and then
  lose it. Two bounded windows remain, both crash-only (the running
  process sees the durable state throughout): a crash between publishing
  a session and recording its agent id (`Provision` persists the agent
  before the address wait, and `start` persists again after `Provision`),
  bounded by retrying `rm`/`ls` from the session file; and the evidence
  ordering in `rm --force`: a crash after `Release` (machine released,
  deploy key deleted) but before the session file is removed leaves a
  session record pointing at a gone machine; re-run `rm` on it, or delete the
  file by hand.
  A Grok agent whose session file is gone (deleted, a lost laptop) can
  still hold its VM: `sortie doctor --backend=grok` lists it and
  `sortie rm --force AGENT` archives it. An agent from the first window
  still has Grok's own title, so doctor cannot tell it from the
  account's other agents; its prompt releases the VM once no machine
  has connected for 20 minutes.
- **RPO, remote-only work:** everything `gauntlet` committed or pushed
  not, until `pull` or a push copies it off the machine. That window is
  the whole run; there is no point-in-time recovery of it (GitHub history
  is the PITR for pushed branches).
- **RTO:** manual. A lost laptop re-provisions a fresh machine and
  re-runs; a corrupt session file is fixed or deleted by hand (below);
  a bad release is a fresh download of the prior tag (below).

Disasters:

- **Laptop/local disk loss.** RPO is everything not yet `pull`ed or
  pushed: remote-only commits die with the session records that could
  reach them. Back up the state dir with your normal home backup;
  nothing restores a live cloud VM from it (the tailcat address is only
  useful while the agent holds its turn open). Restore is a plain
  copy back to `/sortie/`, but a copy that widens
  modes (e.g. `cp`/`tar` without `-p`, a backup tool defaulting to
  0644) restores files `Load` then refuses as corrupt ("permissions …
  are wider than 0600" is the ownership guard, not damage):
  re-tighten before first use with `chmod 700` on the state and
  `logs/` dirs and `chmod 600` on `*.json` and `logs/*`, owned by you.
  A symlinked or foreign-owned restored file stays refused; copy it
  as a regular file owned by you. A restored session records the old
  machine's absolute repo path (`Dir`); id-less commands from the
  re-cloned repo at its new path still reach it when that path is gone
  because `Resolve` falls back to the newest session for the same GitHub
  repo (`TestResolveRestoredMovedRepo`), never across repos, and only
  while no session's recorded path still exists. Then verify before trusting it:
  `sortie ls` must list the restored sessions with no corrupt
  warnings (any named file is still refused; re-check its mode/owner
  or fix/delete it per Corrupt session file below), and a `logs/ID.log`
  you expect is present. Note the restore proves only the local files:
  a restored cloud session's tailcat address is useful only while its
  agent still holds the turn open, and sessions whose machines are
  already gone need `rm` (or a manual forget), not attach.
- **Corrupt session file.** `Load` rejects it (unknown fields, id
  mismatch, trailing data). `List` skips corrupt files and names them
  in its error instead of blocking every session: `ls` warns and lists
  the survivors, `Resolve` by repo still reaches a good session, and
  only `rm --all` fails closed on the named error (a sweep claiming
  "every session" must not silently leave one behind). When every file
  is corrupt, `Resolve` fails closed on the named error too instead of
  claiming the store is empty. Fix or delete
  the one named `*.json` file by hand, then retry; that machine is
  then unreachable by id, so release it in the provider dashboard and
  delete its deploy key (`gh api repos/OWNER/REPO/keys`) yourself.
  Explicit-id commands naming the corrupt file still fail in `Load`.
- **Rollback of the binary must not strand state.** Session JSON is
  additive (new keys added with `omitempty`, existing keys never
  renamed/removed), so a *newer*
  binary loads files an older release wrote. The reverse is false:
  `Load` disallows unknown fields, so a file a newer release wrote with
  a new key is rejected as corrupt by an older binary, so downgrading the
  tool after a bad release therefore fails closed on any session that
  release touched, until those files are deleted by hand (above) or the
  fixed release replaces them. Do not roll back with live sessions you
  still need; finish or `rm` them on the current version first. If you
  must downgrade with such files present: after renaming `.prev` back,
  the older binary names each rejected file as corrupt; `ls` still
  lists the survivors, and each rejected session must be finished or
  `rm`ed by hand *before* the downgrade if its machine is still needed
  (after the downgrade it is unreachable by id: release it in the
  provider dashboard and delete its deploy key yourself, per Corrupt
  session file). Deleting the JSON alone never touches the machine.
- **Bad deploy / rollback.** There is no schema to migrate: the session
  JSON contract above is the whole compatibility surface. `update`
  keeps the replaced binary beside the executable as `<binary>.prev`
  (one generation, replaced on each update; the update message names
  it; the link is directory-fsynced before the new binary installs and
  a failed link aborts the update with the old binary intact, so a
  crash cannot leave the new release beside an absent/stale `.prev`), so rolling back a bad release is renaming it back locally,
  subject to the session-JSON trap above: finish or `rm` live
  sessions on the current version first, or the older binary rejects
  them as corrupt. Verify the rollback the same way as a restore:
  run the rolled-back binary's `ls`/`version` and confirm your
  sessions still list; a `.prev` that itself fails to run is a fresh
  download of the prior tag, not a reason to stay on the bad release.
- **Malicious/fat-finger deletion.** `rm --force` is the
  mass-destruction path: it skips the unpushed-work refusal. It still
  records dropped shas first (above) and accepts no confirmation
  prompt, so treat `--force --all` as `rm -rf` of every session's
  remote checkout. The same GitHub token deletes data (deploy keys)
  and protection (the key itself); the saved logs/`ID.dropped` files
  are the only same-credential survivors.

- **Bad-deploy data loss (logical corruption).** There is no
  point-in-time recovery of the state dir beyond your home backup's
  own history: a bad release that writes a corrupt session file, or a
  fat-fingered deletion of the state dir, is recovered by restoring
  the previous home-backup generation, not by anything this tool
  keeps. The generations this tool does keep locally are narrow: the
  `.prev` binary (one generation, for rolling back the tool itself,
  above) and the saved `logs/ID.log`/`ID.dropped` files beside the
  sessions (they survive the session file, not the state dir).
  Signaled corruption is at least loud: `Load` refuses unknown
  fields, id mismatch, and mode/owner widening, and `List` names
  corrupt files instead of silently dropping them, so a truncated or
  half-written file never loads as a plausible session.

Known gaps: no point-in-time recovery of remote-only work (GitHub
history is the PITR for pushed branches); backup of the state dir
itself is the operator's existing home backup, not scheduled here.
Restore of the state dir *is* proven by an automated copy test
(`TestRestoreCopiedStore` in `internal/session`): a byte-for-byte copy
of the tree mounted at a different path lists and loads its sessions
and logs, and stays writable through the durable save path. It has
never been drilled against a real lost laptop (real home-backup
tooling, real disk loss), so treat RTO above as an estimate, not a
measured drill.
