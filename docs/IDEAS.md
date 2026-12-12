# Ideas

## GitHub API access for Gauntlet workers

Deferred forwarding the host’s GitHub token over SSH for jobs that need API access. Worker processes would inherit its permissions. The [Gauntlet profile](profiles/gauntlet.md) copies Git author identity and microagent configuration while keeping the token on the host.

## Launcher-generated tailcat key

Deferred generating the VM's tailcat key on the launcher so its address is known before boot and needs no rendezvous. Delivery goes through the Grok boot terminal, which stores a private key with Cursor, outside the SSH-only secrets rule. [Lab report](labs/address-discovery-and-profile-e2e.md#address-discovery-without-ntfy)
