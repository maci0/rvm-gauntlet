#!/usr/bin/env bash
set -euo pipefail

profile=$1
deadline=$2
umask 077
HOME=$(mktemp -d /scratch/service.XXXXXXXX)
export HOME
export XDG_CONFIG_HOME="$HOME/config" XDG_DATA_HOME="$HOME/data"
export XDG_CACHE_HOME="$HOME/cache" XDG_STATE_HOME="$HOME/state" TMPDIR="$HOME"
cd "$HOME"
unset HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy

if [[ $profile == ray ]]; then
  cat > job.py <<'PY'
import ray

ray.init(num_cpus=1, include_dashboard=False)
try:
    task = ray.remote(lambda: 42)
    assert ray.get(task.remote()) == 42
finally:
    ray.shutdown()
PY
  exec bash /profile.sh job.py
fi

http() {
  curl --fail --silent --show-error --max-time 2 "$@"
}

case $profile in
  code-server)
    export CODE_SERVER_PORT=8080 PASSWORD=sortie-test-password
    probe() {
      local body
      body=$(http http://127.0.0.1:8080/healthz) &&
        [[ $body =~ \"status\"[[:space:]]*:[[:space:]]*\"(alive|expired)\" ]]
    }
    ;;
  jupyter)
    export JUPYTER_PORT=8888 JUPYTER_TOKEN=sortie-test-token
    probe() { http -H "Authorization: token $JUPYTER_TOKEN" http://127.0.0.1:8888/api/status | jq -e 'has("kernels")' >/dev/null; }
    ;;
  ollama)
    export OLLAMA_PORT=11434
    probe() { OLLAMA_HOST=127.0.0.1:11434 ollama list >/dev/null; }
    ;;
  playwright)
    export PLAYWRIGHT_PORT=3000
    probe() { : </dev/tcp/127.0.0.1/3000; }
    ;;
  postgres)
    export POSTGRES_PORT=5432 POSTGRES_PASSWORD=sortie-test-password PGCONNECT_TIMEOUT=2
    probe() {
      local reply
      reply=$(PGPASSWORD=$POSTGRES_PASSWORD psql -XAtw -h 127.0.0.1 -p "$POSTGRES_PORT" -U postgres -d postgres -c 'SELECT 6 * 7') &&
        [[ $reply == 42 ]]
    }
    ;;
  redis)
    export REDIS_PORT=6379
    probe() {
      local reply
      reply=$(redis-cli -h 127.0.0.1 -p "$REDIS_PORT" SET sortie:probe 42) &&
        [[ $reply == OK ]] &&
        reply=$(redis-cli -h 127.0.0.1 -p "$REDIS_PORT" GET sortie:probe) &&
        [[ $reply == 42 ]]
    }
    ;;
  vllm)
    export VLLM_PORT=8000
    probe() { http http://127.0.0.1:8000/v1/models | jq -e '.data | length > 0' >/dev/null; }
    ;;
  *)
    exit 2
    ;;
esac

bash /profile.sh > profile.log 2>&1 &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null || :; wait "$pid" 2>/dev/null || :' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Probes explicitly return failure while the service starts.
# shellcheck disable=SC2310
until probe > probe.log 2>&1; do
  if (( SECONDS >= deadline )) || ! kill -0 "$pid" 2>/dev/null; then
    echo "$profile: service exited or did not become ready within ${deadline}s" >&2
    cat profile.log probe.log >&2
    exit 1
  fi
  sleep 0.25
done

kill -TERM "$pid"
if wait "$pid"; then
  status=0
else
  status=$?
fi
trap - EXIT
if (( status != 0 )) && { [[ $profile == postgres || $profile == redis ]] || (( status != 143 )); }; then
  cat profile.log >&2
  exit "$status"
fi
