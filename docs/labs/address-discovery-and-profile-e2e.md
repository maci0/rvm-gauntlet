# Address discovery without ntfy, and profile end-to-end runs

Tested 2026-12-11 against Grok Cloud Agent VMs and local libvirt VMs.

## Address discovery without ntfy

A cloud VM reports its tailcat address to a random ntfy.sh topic (`internal/ntfy`). Anyone who learns the topic, or the ntfy operator, can post a different address, and the tailcat path checks no SSH host key ([threat model](../THREAT_MODEL.md) T2, B4, B6). Three model-free channels from the VM were tried.

| Channel | Result | Writers | Retries and resume |
|---|---|---|---|
| Git ref `refs/sortie/<topic>` pushed from the VM | works on Grok | holders of a push token for the repo | ref persists until sortie deletes it |
| Grok agent store (`/cursor/stores`, FUSE) | blocked | n/a | n/a |
| tailcat key generated on the launcher | works | n/a: the address is known before boot | address fixed from the start |

**Git ref.** Grok writes a GitHub App installation token into the VM's `~/.gitconfig` as `url.<token-url>.insteadOf` rules for every GitHub URL form, so a plain script pushes without the model. `git commit-tree` of the empty tree with message `tailcat=<address>`, pushed to `refs/sortie/probe-test`, was read back through `GET /repos/{repo}/git/ref/sortie/probe-test` and the commit API, then deleted with `DELETE /repos/{repo}/git/refs/sortie/probe-test`. The token is in the config key name, so `git config --get-regexp` prints it. It expired one hour after issue. The repo's workload can read it too, so a hostile workload could still post a fake address (T2 unchanged). Antigravity VMs were not checked for push credentials.

**Agent store.** The VM mounts `cursor-agent-store` at `/cursor/stores` (`self`, `user/canvases`) and can write there. `ListAgentStoreFiles`, `ReadAgentStoreFile` and `MintAgentStoreToken` all answered `Agent store sync is not enabled`, an account-side setting.

**Launcher-generated key.** `tailcat genkey --key=FILE --fixed-region` on the launcher printed the address. `tailcat serve --key=FILE --ssh-authorized-keys=... ssh` on the VM listened on that exact address, and `tailcat ssh ubuntu@<address>` reached it. The relay region is picked near the launcher (Tokyo, region 304, in the test), not near the VM. Delivering the key needs the boot terminal in the Grok environment, which stores a private key with Cursor; the [secrets rule](../../AGENTS.md) allows secret upload only over SSH. Overlapping launches for one repo get no boot terminal, so they would still need a rendezvous.

**Proposal (not built).** Push the git ref from the boot terminal and the prompt's step 1, poll and delete it from sortie with the GitHub token, keep the one-address conflict rule, and keep ntfy as the fallback until both backends are proven.

## k0s worker

Two fresh Ubuntu 24.04 libvirt VMs on the default network: a controller-only k0s v1.37.3+k0s.0 (same pinned binary and SHA-256 as `profile_k0s.sh`) and a worker started with `sortie run -d --backend=ssh --host=ubuntu@<worker> --env-file=k0s.env k0s`.

- The worker went `Ready` in about 80 s; a busybox pod scheduled on it resolved `kubernetes.default.svc.cluster.local`.
- Before the fix, `sortie rm` left kube-proxy, kube-router, coredns, metrics-server and konnectivity running. On a rerun, k0s died by SIGPIPE writing to the log pipe `rm` had closed, and its orphaned containerd held `/run/lock/sortie-k0s-worker.lock` (seen in `/proc/locks`).
- After the fix (fc8527b, [k0s profile](../profiles/k0s.md)), `rm` stopped the worker and ran `k0s reset`: no k0s, containerd, pause, kube-proxy, kube-router or coredns process remained, both data dirs were removed and the lock was free. kube-proxy's iptables rules stay until reboot.

## Geekbench

Fresh Grok VMs, `sortie run -d --backend=grok geekbench`, unlicensed.

- Before the fix: Geekbench 6.7.1 exited 255 in Object Detection after 234,923 `munmap(): Cannot allocate memory` lines, with 15 GB free, at `vm.max_map_count` 65530. At 262144 it finished, but the profile refused the run: unlicensed Geekbench prints only its browser.geekbench.com URL, never scores, and that page sits behind a Cloudflare challenge.
- After the fix (caadaac, [Geekbench profile](../profiles/geekbench.md)), session 20261211-171833: exit 0, `raised vm.max_map_count from 65530 to 262144 for Geekbench`, no `munmap` errors, empty `errors` with `result_url` https://browser.geekbench.com/v6/cpu/19585974, and the limit back at 65530 after the run.
