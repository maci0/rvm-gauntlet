# Grok cloud VM

```mermaid
flowchart LR
    A["Sortie"]
    B["Grok Cloud Agent"]
    C["Private ntfy topic"]
    A -->|request VM| B
    B -->|publish tailcat address| C
    C -->|poll address| A
    A -->|SSH over WireGuard| B
```

```sh
grok login
sortie up --backend=grok --profile=shell --detach
```

Use a clean, pushed GitHub branch and an unencrypted SSH file key. Sortie uses the local Grok login to start a Cloud Agent for the repo and branch. The VM starts tailcat with the launcher's public key and posts its WireGuard address to a random ntfy topic. Sortie reads the address and connects over SSH. Keep secrets out of `--message`, which Grok receives as prompt text.

For a detached session, run the polling script on a host you control, replacing ID with the printed session ID:

```sh
scripts/grok-keepalive.sh ID
```

It calls `sortie status` every 600 seconds by default. Set `SORTIE_KEEPALIVE_SECONDS` to change the interval. Sortie can reopen a finished turn while the VM is needed. The agent holds its own turn with `sleep 3500`; the poll is the safety net for a turn that ended early.

The login sortie uses is the `cursor::session` token in `~/.grok/auth.json`, a 60-day JWT that sortie reads on every RPC and never refreshes. After it expires, `sortie status` and `up` fail with 401 until the `grok`/`cursor-agent` CLI refreshes the file or `grok login` runs. A 60-day lifetime needs no refresh code for normal use.

A host-side keepalive can also be deterministic: `POST https://api2.cursor.sh/aiserver.v1.BackgroundComposerService/AddAsyncFollowupBackgroundComposer` with `Authorization: Bearer` set to that token and `{"bcId":AGENT,"followup":"Keepalive. Reply ok and end your turn."}`. It starts a short turn and refreshes the idle timer; the provider recycles an idle VM on lifecycle timers (self-hosted workers default to a 3600 s idle release). The tokens visible in a running VM (`exec-daemon --trace-auth-token`, `--auth-token`) are OTLP and local-daemon credentials, not composer logins.

Reauthenticate with `grok login` if the login expires. Explicit `sortie rm` releases the VM and permanently deletes its conversation. Cloud shell removal needs `--force`.

[Observed capacity](../labs/vm-benchmarks.md) · [Keepalive service](../labs/grok-tailscale-kubernetes.md#keep-grok-sessions-active)
