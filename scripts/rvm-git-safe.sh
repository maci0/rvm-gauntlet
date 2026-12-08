#!/bin/sh
# rvm-git-safe: run git with rvm-gauntlet's hardened -c prefix so a crafted
# .git/config in an untrusted checkout cannot execute code while you merely
# inspect it (core.fsmonitor off, pager cat, hooks /dev/null, sshCommand
# batch-mode ssh, credential helper cleared, protocol.allow=user,
# diff.external cleared, attributes file /dev/null), plus per-driver pins
# for every filter/textconv/merge driver the repo config names (clean/
# smudge/textconv to cat, process/external-command/merge drivers emptied) --
# the same policy internal/gitrepo applies to the tool's own git calls.
# This wrapper covers your own interactive git in the checkout.
# Usage: rvm-git-safe <git args...>
set -eu
real_git=$(command -v git) || { echo "rvm-git-safe: git not found on PATH" >&2; exit 127; }

# Platform null device + temp root: a hardcoded /dev/null is a relative
# path on Windows (git would hunt a hooks dir literally named dev/null
# under a crafted repo), and /tmp does not exist there either. Mirrors
# internal/gitrepo's os.DevNull pin; TMPDIR/TEMP/TMP fall through on POSIX
# where TEMP/TMP are usually unset.
case "$(uname -s 2>/dev/null || echo unknown)" in
  MINGW*|MSYS*|CYGWIN*) devnull=NUL ;;
  *) devnull=/dev/null ;;
esac
tmp_root=${TMPDIR:-${TEMP:-${TMP:-/tmp}}}

# Strip caller GIT_CONFIG_* env config (same rule as
# gitrepo.sanitizedGitEnv): an env-defined driver would otherwise escape
# the listing below, and a caller GIT_CONFIG_COUNT would collide with the
# pins set further down.
env_list=$(env)
while IFS= read -r line; do
  v=${line%%=*}
  case $v in
    GIT_CONFIG_COUNT|GIT_CONFIG_PARAMETERS|GIT_CONFIG_KEY_*|GIT_CONFIG_VALUE_*) unset "$v" ;;
    *) ;;
  esac
done <<EOF
$env_list
EOF

# The repo for the driver listing is the one the caller's args select: a
# leading -C <dir> pair, else the working directory (git resolves GIT_DIR
# itself, exactly as gitrepo.configListArgs does).
repo_dir=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-C" ]; then
    repo_dir=$a
    break
  fi
  prev=$a
done
if [ -n "$repo_dir" ]; then
  listing=$("$real_git" -C "$repo_dir" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" config --list --show-scope 2>/dev/null || true)
else
  listing=$("$real_git" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" config --list --show-scope 2>/dev/null || true)
fi

# Pin every local-scope driver the repo config names, mirroring
# gitrepo.driverOverrides. Plain (non-z) listing: a value embedding a
# newline can forge a fake local line, which only adds a spurious pin
# (fail-safe: never enables a command). Names outside a bare token are
# skipped; git cannot address such a driver by name. Pins ride the
# GIT_CONFIG_COUNT env tier (command-tier precedence, above repo config),
# so the caller's argv stays verbatim.
#
# A driver name may itself contain "=" (subsection a=b in
# filter.a=b.clean): splitting the listing line at the first "=" would
# truncate the key there and let that driver's command run. Try every
# "=" split instead and pin at the first whose key ends in a known
# driver suffix; a wrong split at worst adds a spurious pin. The pins
# file is tab-separated for the same reason (key may contain "=").
tab=$(printf '\t')
i=0
# mktemp (0600, O_EXCL): the pins file is sourced by the loop below, so a
# predictable /tmp name is a symlink pre-plant that would truncate a
# victim file and feed attacker lines into the exec'd git's env config.
pins_file=$(mktemp "$tmp_root/rvm-git-safe.XXXXXX") || exit 99
trap 'rm -f "$pins_file"' EXIT HUP INT TERM
printf '%s\n' "$listing" | while IFS= read -r line; do
  case $line in
    local"$tab"*) ;;
    *) continue ;;
  esac
  kv=${line#local"$tab"}
  rest_kv=$kv
  prefix=""
  while [ -n "$rest_kv" ]; do
    case $rest_kv in
      *=*) ;;
      *) break ;;
    esac
    key=$prefix${rest_kv%%=*}
    after=${rest_kv#*=}
    r=${key#*.}
    name=${r%.*}
    case $name in
      ""|*[!A-Za-z0-9._=-]*) pin_val="" ;;
      *)
        pin_val=""
        case $key in
          filter.*.clean|filter.*.smudge) pin_val="cat" ;;
          diff.*.textconv) pin_val="cat" ;;
          filter.*.process|diff.*.command|merge.*.driver) pin_val="" ;;
          *) ;;
        esac
        # Distinguish "pin to empty" from "no pin": only suffix-bearing
        # keys above pin, and they pin even when pin_val stays empty.
        case $key in
          filter.*.clean|filter.*.smudge|filter.*.process|diff.*.textconv|diff.*.command|merge.*.driver)
            printf '%s\t%s\n' "$key" "$pin_val"
            break
            ;;
          *) ;;
        esac
        ;;
    esac
    prefix="$key="
    rest_kv=$after
  done
done > "$pins_file" || true
while IFS="$tab" read -r k v; do
  [ -n "$k" ] || continue
  # shellcheck disable=SC2034 # k/v consumed by the eval assignments below
  # k holds only a validated driver name and v a fixed cat/empty value.
  eval "GIT_CONFIG_KEY_$i=\$k"
  eval "GIT_CONFIG_VALUE_$i=\$v"
  eval "export GIT_CONFIG_KEY_$i GIT_CONFIG_VALUE_$i"
  i=$((i + 1))
done < "$pins_file"
rm -f "$pins_file"
trap - EXIT HUP INT TERM
if [ "$i" -gt 0 ]; then
  GIT_CONFIG_COUNT=$i
  export GIT_CONFIG_COUNT
fi

exec "$real_git" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" "$@"
