# Reproducible workers

Use Compose for identical files, setup and readiness checks across workers. Run commands from the project directory. Local paths resolve against the launcher's current directory, including when using a saved template.

```yaml
services:
  worker:
    backend: ssh
    host: builder
    profile: ./scripts/worker.sh
    workdir: /srv/build
    upload:
      - ./src:/srv/build/src
    cache:
      - ~/.cache/go-build
    setup:
      - ./scripts/bootstrap.sh
    healthcheck:
      command: test -f ready
      interval: 2s
      timeout: 1m
    connect_attempts: 5
    restart: on-failure
    ttl: 4h
```

1. Check the plan with `sortie compose config`. Use new upload destinations. Pin an image by digest in `image` and use the service's `lock` mapping to check local dependencies. Each key is a file path and each value its lowercase SHA-256 digest. For example, use the digest from `sha256sum scripts/bootstrap.sh` for the key `./scripts/bootstrap.sh`. A mismatch aborts the plan. Locks check local files only.
2. Run `sortie compose up -d`. Sortie uploads inputs, restores available [build caches](sync.md) and pipes each setup file to Bash over SSH in order. Setup runs in the login directory, before the profile starts. Setup and health checks run on the host even for container profiles. Use trusted manifests. Keep credentials in private env files. Setup does not source the profile environment.
3. The optional readiness command runs in the requested workdir. It retries until success or timeout (defaults of two seconds between checks and one minute total). Failure triggers launch rollback. On persistent machines, files and other changes outside the session directory can survive rollback.
4. Save reusable outputs with `sortie cache-save worker` or [archive artifacts](../sessions/archive.md) before removal. Use `sortie compose --dry-run down` to preview cleanup.

For Gauntlet, `versions` maps `gauntlet` and `microagent` to exact release tags. Omitted entries use the latest release. Sortie checks the returned tag and verifies release checksums. The Paseo profile always resolves the latest stable fork release. Use `sortie -o json snapshot ID` for recorded tool versions, profile, backend and base revision. The snapshot excludes launch arguments, environment variables, addresses and file contents.

`connect_attempts` sets the initial SSH attempt count (1–20, default 5). Dial retries reuse the same machine. Workload retries require a detached script on Unix and reuse its machine and uploaded environment. TTL starts with provisioning. It cannot be combined with declared downloads. Compose `timeout` still limits the wait phase. See [supervision](../sessions/supervision.md).
