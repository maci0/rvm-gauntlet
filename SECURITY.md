# Security

rvm-gauntlet is a single-user CLI: it runs gauntlet for a local git repo on
a remote machine (Grok/Antigravity cloud VM, or an SSH server you own),
uploading binaries and secrets to that machine over SSH. The full attack
surface, trust boundaries, and risk ranking are in
[docs/THREAT_MODEL.md](docs/THREAT_MODEL.md).

What the code actually does, so expectations match reality:

- SSH to your own server is verified against `~/.ssh/known_hosts`, as with
  `ssh` itself (`internal/vm/vm.go`). SSH to a cloud VM is authenticated by
  the tailcat (WireGuard) address posted to a random ntfy.sh topic; the SSH
  host key is not separately checked on that path, because the address
  itself is the server's key (`internal/vm/vm.go` `dialTailcat`). That
  makes topic secrecy load-bearing — see threat T2 in the threat model.
- Secrets (your microagent config and a fresh per-session deploy key) are
  uploaded only over SSH at mode 0600, and never appear in a cloud agent's
  prompt (`internal/cli/run.go`). The GitHub token and SSH private key
  never leave your machine. The ntfy topic, the SSH public key, and the
  tailcat address do travel outside SSH (agent prompt, ntfy.sh).
- Downloaded releases (gauntlet, microagent, and `rvm-gauntlet update`)
  are SHA-256-checked against the checksum file from the same GitHub
  release. That detects corruption and mismatched assets; it is not a
  signature, and it does not protect against a compromised release itself
  (threat T1 in the threat model).
- On the machine, gauntlet and microagent run as your SSH user with the
  uploaded secrets on the same filesystem. rvm-gauntlet provides no
  isolation between the workload (the repo being worked on) and those
  secrets beyond filesystem modes (threat T3).

## Reporting a vulnerability

No disclosure contact or supported-versions policy is published in this
repository yet. Do not invent one from this file: use the repository's
normal maintainer channel (for example a GitHub issue or private
vulnerability reporting if the maintainer enables it) and keep the report
as concrete as possible — affected command, backend, versions, and the
code path involved. Maintainers: publishing a contact and a
supported-version window, then linking them here, remains an open item
(see §9 of the threat model).

Supported versions: no policy is stated in the repository. The only
versions with any security maintenance signal are the tagged releases in
CHANGELOG.md consumed by `rvm-gauntlet update`.
