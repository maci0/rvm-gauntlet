#!/bin/bash
# tmux session rvm-<id>: run gauntlet with the forwarded flags, record its exit status, and on a cloud
# VM release it unless the session keeps it. Stays open in a shell so the output can be read after.
# shellcheck source=/dev/null # vars is rendered per session by rvm-gauntlet
. "$(dirname "$0")/vars"
export PATH="$D/bin:$PATH" MICROAGENT_CONFIG="$D/microagent.toml"
# One-shot guard: run.sh is normally launched once by setup.sh in tmux, but a
# replay (direct invocation, tmux died and the launcher retries setup.sh)
# must not run gauntlet twice — duplicate commits, pushes and review passes.
# The marker is claimed atomically (noclobber create) before gauntlet starts
# and exit-code is recorded as before; a second execution, live or finished,
# is a no-op. A stale marker from a killed run blocks only a manual relaunch,
# never an automatic one: nothing re-runs run.sh on its own after a kill.
if [ -e "$D/exit-code" ] || ! (set -o noclobber; : > "$D/running") 2>/dev/null; then
  exit 0
fi
cd "$WORKDIR" || exit 1
mkdir -p "$HOME/.cache"
extra=(--sandbox-write "$HOME/.cache")
log=(--log "$D/gauntlet.log")
# only a review run takes these; subcommands like version or runs reject flags they do not own
case ${ARGS[0]:-} in ""|-*|review) ;; *) extra=() log=() ;; esac
for a in "${ARGS[@]}"; do
  case $a in
    --no-sandbox) extra=() ;;
    --log|--log=*) log=() ;;
  esac
done
gauntlet "${ARGS[@]}" "${extra[@]}" "${log[@]}"
code=$?
echo "$code" > "$D/exit-code"
echo "gauntlet exited with $code"
if [ -n "$CLOUD" ] && [ -z "$KEEP" ]; then
  touch "$RELEASE"
  echo "VM released: the agent ends its turn at its next check and the provider recycles the VM after that."
fi
exec bash
