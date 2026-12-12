# Managed Nomad integration test

Run one test at a time as a regular user on Linux amd64 or arm64 with Go and Python 3.10+. The Sortie-managed server and two loopback Nomad clients need free TCP ports 4646–4648 and UDP port 4648.

Build Sortie from the checkout and supply the matching [Nomad 2.1.1 release ZIP](https://releases.hashicorp.com/nomad/2.1.1/). The runner checks the archive against Sortie's pinned SHA-256 and installs it into a fresh `XDG_STATE_HOME`. The run requires no downloads or credentials.

```sh
go build -o /tmp/sortie-nomad-e2e ./cmd/sortie
python3 scripts/e2e-nomad/run.py /tmp/sortie-nomad-e2e /path/to/nomad_2.1.1_linux_amd64.zip
```

The test places two concurrent batch allocations on distinct clients. It holds both tasks past the idle threshold, restarts the server through `sortie nomad start` with the same state, and verifies that both allocation IDs and task processes survive. It then schedules another allocation, completes and purges both jobs, stops the clients, and waits for the supervisor to shut down from idleness. A final start checks that the job purge persisted.

Workers execute only the test's marker task via `raw_exec` as the calling user. The runner stops its processes and removes temporary state on exit. A failure prints the server and client logs. Client setup is local, so the test covers the managed control plane and Nomad scheduling without provisioning Sortie workers.

## SSH worker with mTLS and ACLs

On Linux amd64, use the same binary, archive and free ports. This test also
requires Bash, tmux, OpenSSL 3, curl and standard Linux tools. Run it separately
from the two-client test.

```sh
SORTIE_NOMAD_E2E_BINARY=/tmp/sortie-nomad-e2e \
SORTIE_NOMAD_E2E_ZIP=/path/to/nomad_2.1.1_linux_amd64.zip \
go test -count=1 -timeout=4m -v ./scripts/e2e-nomad
```

Use absolute paths. The fixture starts a key-authenticated SSH server on an
ephemeral loopback port and pins its host key. Sortie uploads the stock Nomad
profile and worker credentials over SSH, starts the worker through a private
tmux socket, and waits for registration on the managed server. A fixture-only
`sudo` shim runs the agent as the calling user, redirects its data into the
temporary guest home and adds loopback and `raw_exec` settings. The test stages
the checksum-verified Nomad binary in the guest cache before launch.

The test checks that HTTPS requires a client certificate and that the ACL
rejects requests without a token. It checks that a node-read token can list
nodes and cannot list jobs. It verifies the registered worker's Sortie
session ID and credential permissions, runs a batch task on that worker,
purges the job, removes the worker through Sortie and stops the managed server.
The fixture uses temporary homes, certificates, tokens and state.
