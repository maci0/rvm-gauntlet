#!/usr/bin/env bash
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
# gauntlet sets GIT_SSH_COMMAND=ssh unless it is already set, which overrides the checkout's
# core.sshCommand (setup.sh's deploy-key command for host alias rvm-github), so every push failed.
if ssh_cmd=$(git config core.sshCommand); then
  export GIT_SSH_COMMAND="$ssh_cmd"
fi
# A UTF-8 locale unless one is set: under C or POSIX, gauntlet's dashboard and the agents' output
# lose every non-ASCII character.
case ${LC_ALL:-${LC_CTYPE:-${LANG:-}}} in
  *[Uu][Tt][Ff]-8* | *[Uu][Tt][Ff]8*) ;;
  *) export LANG=C.UTF-8 LC_ALL=C.UTF-8 ;;
esac
# A cloud agent installs the repository's dependencies after posting its address: wait (bounded) for
# its ready file, then load ~/.profile, where it may have put new tools on PATH. $D/bin stays first.
if [ -n "$CLOUD" ] && [ -n "${READY:-}" ]; then
  waited=0
  [ -e "$READY" ] || echo "rvm-gauntlet: waiting up to $((READY_WAIT / 60)) min for the agent to install the repository's dependencies"
  while [ ! -e "$READY" ] && [ "$waited" -lt "$READY_WAIT" ]; do
    sleep 2
    waited=$((waited + 2))
  done
  if [ -e "$READY" ]; then
    echo "rvm-gauntlet: the agent reports:"
    summary=$(head -c 4000 "$READY")
    tr -d '\000-\010\013-\037\177' <<< "$summary"
  else
    echo "rvm-gauntlet: no report from the agent after $((READY_WAIT / 60)) min; starting gauntlet anyway"
  fi
  # shellcheck source=/dev/null
  [ -r "$HOME/.profile" ] && . "$HOME/.profile"
  export PATH="$D/bin:$PATH"
fi
mkdir -p "$HOME/.cache"
extra=(--sandbox-write "$HOME/.cache")
log=(--log "$D/gauntlet.log")
# only a review run takes these; subcommands like version or runs reject flags they do not own
case ${ARGS[0]:-} in ""|-*|review) ;; *) extra=() log=() ;; esac
for a in "${ARGS[@]}"; do
  case $a in
    --no-sandbox) extra=() ;;
    --log|--log=*) log=() ;;
    *) ;;
  esac
done
gauntlet "${ARGS[@]}" "${extra[@]}" "${log[@]}"
code=$?
# The exit-code file is how `wait` learns the result: a failed write must be
# loud here (and the run counts as not-exited), never a silent missing file
# that `wait` reports as "gone" with no run state at all.
# Record via temp + rename: a plain > truncation torn by a kill mid-write
# leaves an empty/partial exit-code — which setup.sh's guard reads as
# "finished" and wait misparses — while the rename publishes the whole
# record or none, so a rerun (blocked by the guard anyway) can never
# observe a half-written status.
if ! { printf '%s\n' "$code" > "$D/.exit-code.tmp.$$" && mv -f "$D/.exit-code.tmp.$$" "$D/exit-code"; }; then
  rm -f "$D/.exit-code.tmp.$$"
  echo "rvm-gauntlet: failed to record exit code $code in $D/exit-code" >&2
fi
echo "gauntlet exited with $code"
if [ -n "$CLOUD" ] && [ -z "$KEEP" ]; then
  touch "$RELEASE"
  echo "VM released: the agent ends its turn at its next check and the provider recycles the VM after that."
fi
# Keep the pane open on the shell that ran us. $0 is this script's path
# (the shebang runs the interpreter with the script as its argument), so
# exec'ing $0 would just re-run this script into its one-shot guard and
# close the pane over the message above. $BASH is the running bash's own
# absolute path, set by bash itself; prefer $SHELL (the login shell the
# user expects) when it names an executable, else $BASH. A bare exec would
# re-resolve on the (possibly $D/bin-prepended, musl-minimal) PATH.
if [ -n "${SHELL:-}" ] && [ -x "${SHELL}" ]; then
  exec "${SHELL}" || { echo "rvm-gauntlet: failed to exec shell ${SHELL}" >&2; exit 1; }
fi
exec "${BASH:-bash}" || exit 1
