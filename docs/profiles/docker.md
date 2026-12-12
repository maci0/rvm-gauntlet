# Docker

The `docker` profile starts Docker Engine on the worker and waits for its local Unix socket to respond. It installs `docker.io` from the worker's configured apt repositories if the Docker client or daemon is missing. On other Linux distributions, install Docker Engine and its service first. The worker needs root or passwordless sudo.

```sh
sortie run -d --keep docker
sortie wait ID
sortie ssh ID 'sudo -n docker run --rm hello-world'
sortie rm ID
```

Use `--keep` to retain a cloud VM after the readiness check exits. Use the returned session ID in the remaining commands. Omit `sudo -n` when the SSH user is root or already has Docker access.

Run the profile directly on the worker. It takes no arguments and requires no profile environment variables. It starts Docker for the whole host using the system service when available. Without a service, it starts `dockerd` with a Unix socket and logs to `/var/log/sortie-dockerd.log`. On a persistent SSH host, removing the Sortie session leaves Docker and its data in place.

Use the local socket for [BuildKit](buildkit.md) or [Dev Containers](devcontainer.md). If the worker uses a system service, its Docker configuration controls the endpoints it starts.
