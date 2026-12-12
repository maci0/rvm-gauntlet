# Git ref rendezvous

```mermaid
flowchart LR
    A["Sortie · GitHub token"]
    V["Cloud VM · provider push token"]
    G["GitHub · refs/sortie/&lt;topic&gt;"]
    V -->|"git push commit tailcat=&lt;address&gt;"| G
    G -->|"GET ref and commit, then DELETE ref"| A
    A -->|SSH over WireGuard| V
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class G service
    class V machine
```

```sh
sortie run --rendezvous=gitref shell
```

The bootstrap commits the empty tree with message `tailcat=<address>` in a throwaway repo and force-pushes it to `refs/sortie/<topic>` of the session's repo, using the push credentials the provider puts in the VM's git config (Grok: a GitHub App installation token in `url.<…>.insteadOf` rules). The push's stderr is discarded so a failure cannot print that credential into the agent's conversation. sortie polls `GET /repos/{repo}/git/ref/sortie/<topic>` with its own GitHub token, reads the commit message, then deletes the ref. A failed delete is a warning naming the ref.

The repo must be private: the address carries tailcat's pre-shared key, and a public repo's refs are world-readable. `run` checks visibility before starting a machine.

**Pros**
- Only push-token holders for the repo can post an address: no third party sees it.
- The ref persists until sortie deletes it, so a retried or resumed launch reads the same address.
- No new service: the launcher already holds a GitHub token, and Grok VMs already hold push credentials.

**Cons**
- Needs a private repo.
- Writes a hidden ref to the repo for the seconds between post and delete; a launch killed in between leaves it until deleted by hand.
- The repo's own workload on the VM can read the push token and post a fake address, as it can read the ntfy topic.
- Antigravity VMs have not been checked for push credentials; without them the bootstrap's post fails and the launch times out.
