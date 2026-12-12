# Antigravity remote agent

![Sortie starts the agy TUI in tmux and requests a VM. The remote agent must set up tailcat for SSH.](../assets/diagrams/backend-agy.svg)

```sh
sortie doctor --backend=agy --profile=shell
sortie run --backend=agy shell
```

Sign in to Antigravity and install `agy` and tmux locally. Sortie drives the remote-agent TUI in a detached local tmux session. It asks the agent to start tailcat with your public key and publish its address through ntfy (see [rendezvous](../rendezvous/README.md)). For any profile, `--rendezvous=gitref` checks the private GitHub origin before provisioning. VM push access remains unverified. Tailnet discovery needs a Grok runtime secret. SSH setup must finish before a profile can run.

In the recorded trial, Antigravity provisioned the VM but the agent declined SSH setup. Read the reply with `/resume`. Release closes the local CLI. The remote agent ends its turn when it sees the release marker or its orphan timeout. End a held conversation manually with `/resume` and F4. [Trial results and terminal access](../labs/antigravity-kubernetes.md)

Preflight checks local prerequisites only. Provisioning and agent consent are separate steps. If the agent declines setup, stop the attempt and inspect the conversation before retrying. For a saved session, use `sortie inspect ID` and follow [recovery](../recovery.md) before removal.
