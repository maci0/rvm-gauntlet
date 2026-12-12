# Rendezvous providers

A cloud VM (Grok, Antigravity) starts a tailcat SSH server whose address sortie cannot know in advance. A rendezvous provider carries that address from the VM to the launcher under the session’s random topic. ssh-backend and external-provider sessions report their address directly and use none.

```mermaid
flowchart LR
    A["Sortie"]
    V["Cloud VM · tailcat SSH"]
    R["Rendezvous provider"]
    V -->|"post tailcat=&lt;address&gt; under topic"| R
    R -->|"wait for topic"| A
    A -->|SSH over WireGuard| V
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A localTool
    class R service
    class V machine
```

Pick one per launch with `sortie run --rendezvous=NAME`; the session records it, so a resumed launch waits on the same channel.

| Provider | Setup | Who can post an address | Model-free | Backends |
|---|---|---|---|---|
| [ntfy](ntfy.md) (default) | none | anyone who learns the topic, and the ntfy.sh operator | yes | Grok, Antigravity |
| [gitref](gitref.md) | private GitHub repo | holders of a push token for the repo | yes | Grok verified; Antigravity unverified |
| [tailnet](tailnet.md) | Tailscale auth key as a Grok runtime secret; launcher on the tailnet | nodes holding an auth key for your tailnet | yes | Grok (unverified end to end) |

All post from the same bootstrap shell, run by the Grok boot terminal or the agent's step 1, so no model writes the address. Whoever can post an address decides where sortie sends the deploy key and microagent config: the tailcat path checks no SSH host key, so the address alone authenticates the VM ([threat model](../THREAT_MODEL.md) T2, B4, B6).

The interface is `backend.Rendezvous` (`internal/backend/rendezvous.go`): `postCmd` is the shell the bootstrap runs to post, `WaitAddress` the launcher's wait. [Lab report](../labs/address-discovery-and-profile-e2e.md#address-discovery-without-ntfy) covers the channels tried, including the Grok agent store (blocked) and a launcher-generated tailcat key ([deferred](../IDEAS.md#launcher-generated-tailcat-key)).
