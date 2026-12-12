# Local service profile tests

Run the service profile scripts with real tools in disposable containers on
Linux. The runner needs Python 3.10+, a Docker daemon at
`/var/run/docker.sock`, and images already cached on that daemon.

```sh
python3 scripts/e2e/services.py
python3 scripts/e2e/services.py postgres --image postgres=postgres:18
```

The runner mounts each profile script read-only, bypasses the image entrypoint,
and runs the profile in a fresh temporary home on a container filesystem.
Each container has its own loopback network with no external connectivity or
published ports. The runner uses fixture credentials and removes its containers
and anonymous volumes on exit. If Docker times out during creation, the container may appear after cleanup. Check the printed name with `docker --host unix:///var/run/docker.sock inspect NAME` and remove that fixture with `docker --host unix:///var/run/docker.sock rm -fv NAME`. It neither pulls images nor installs tools.
It tests the profile scripts directly, so SSH, provisioning and CLI routing
are outside its scope.

| Profile | Default cached image | Check |
| --- | --- | --- |
| code-server | `codercom/code-server:latest` | Health endpoint |
| jupyter | `quay.io/jupyter/base-notebook:latest` | Status API with the fixture token |
| ollama | `ollama/ollama:latest` | Model listing API |
| playwright | Supply `--image playwright=IMAGE` | Loopback TCP listener |
| postgres | `postgres:18` | Password-authenticated SQL query and clean shutdown |
| ray | `rayproject/ray:latest` | Local Ray task returns a result |
| redis | `redis:7` | Write and read a key, then shut down cleanly |
| vllm | Supply `--image vllm=IMAGE --model /path/in/image` | Nonempty model listing API |

Use `--image PROFILE=IMAGE` to select a compatible cached image. Images need
Bash and the profile tools on their image PATH. Code-server needs `curl`. Jupyter and vLLM need
`curl` and `jq`. PostgreSQL needs the `postgres` image user, `initdb` and
`psql`. Redis needs `redis-cli`. Ray needs Python with Ray, `ip`, `setpriv`, `unshare --keep-caps`
and a container runtime that permits the profile's nested namespaces. The
vLLM image must contain the model and run with the container's default devices.

Use `--timeout SECONDS` to change the 90-second test budget per profile.
Exit status is 0 when at least one profile passes and no profile fails, 1 on
failure, and 2 when every profile is skipped or an explicitly named profile
is skipped.
