# External provider

```mermaid
flowchart LR
    A["Sortie"]
    B["Provider executable"]
    C["Machine handle and address"]
    A -->|call provision| B
    B -->|return on stdout| C
    C -->|connect over SSH| D["Profile on worker"]
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class A,B,C localTool
    class D machine
```

Install a provider executable on the launcher's PATH. For example, with `sortie-provider-lab` installed:

```sh
sortie up --backend=provider --provider=lab --profile=shell --detach
```

Sortie invokes the executable's `provision` command with a session ID, SSH public key and any repeated `--provider-opt=KEY=VALUE` settings. The provider returns a machine handle and TCP SSH address. Sortie records the handle, verifies the returned host key or uses known_hosts, then runs the profile over SSH.

`sortie status ID` calls the provider's `status HANDLE`. On removal, Sortie calls `release HANDLE` to delete the machine. Providers must reuse the machine on a repeated provision for the same session and accept release of an already-deleted machine. Set `SORTIE_PROVIDER` to supply the default provider name. [Protocol, request fields and response limits](../architecture.md#external-providers)
