# Roadmap

- [x] Standardize the lab and worker profile on k0s.
- [x] Bring the Sortie rename and launch profiles onto main.
- [x] Clarify the CLI and k0s architecture diagrams.
- [x] Harden log capture, forced removal, and profile shutdown.
- [x] Add `prune` for provider-confirmed stopped Grok sessions.
- [x] Add a standalone Geekbench CPU profile.
- [x] Use a configurable 10-minute keepalive interval.
- [ ] Test cloud SSH address discovery without ntfy. Keep the current rendezvous until the replacement supports retries and resumed launches. Channels tried and a proposal: [lab report](docs/labs/address-discovery-and-profile-e2e.md).
- [x] Verify the built-in k0s and Geekbench profiles end to end on fresh VMs ([results](docs/labs/address-discovery-and-profile-e2e.md)).
- [x] Use Sortie names for new CNI installs and preserve the configured bridge on enrolled workers.
- [ ] Rename the existing lab interfaces and CNI config at a maintenance window.
