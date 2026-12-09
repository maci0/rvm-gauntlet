#!/bin/sh
# sortie-git-safe: run git with sortie's hardened -c prefix so a crafted
# .git/config in an untrusted checkout cannot execute code while you merely
# inspect it (core.fsmonitor off, pager cat, hooks /dev/null, sshCommand
# batch-mode ssh, credential helper cleared, protocol.allow=user,
# diff.external cleared, attributes file /dev/null), plus per-driver pins
# for every filter/textconv/merge driver the repo config names (clean/
# smudge/textconv to cat, process/external-command/merge drivers emptied) --
# the same policy internal/gitrepo applies to the tool's own git calls.
# This wrapper covers your own interactive git in the checkout.
# Usage: sortie-git-safe <git args...>
set -eu
real_git=$(command -v git) || { echo "sortie-git-safe: git not found on PATH" >&2; exit 127; }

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

# The options before the subcommand select the repo (-C, --git-dir, -c ...), exactly as for the
# real command, so the listing runs with them. n counts them; a value given as the next argument
# is counted too. Anything after the subcommand is the subcommand's own (diff -C is copy
# detection, not a directory).
n=0
skip=""
for a in "$@"; do
  if [ -n "$skip" ]; then
    skip=""
    n=$((n + 1))
    continue
  fi
  case $a in
    -C|-c|--git-dir|--work-tree|--namespace|--config-env|--super-prefix) skip=1 ;;
    -*) ;;
    *) break ;;
  esac
  n=$((n + 1))
done

# git config --list over the first n arguments. The rotation keeps "$@" quoting intact in POSIX
# sh, which has no arrays. A failed listing fails the wrapper: git run without the pins would run
# the repo's drivers.
listing=$(
  total=$#
  j=0
  while [ "$j" -lt "$total" ]; do
    a=$1
    shift
    if [ "$j" -lt "$n" ]; then set -- "$@" "$a"; fi
    j=$((j + 1))
  done
  exec "$real_git" "$@" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" config --list --show-scope
) || { echo "sortie-git-safe: cannot list the repo's config drivers; refusing to run git unpinned" >&2; exit 1; }

# Pin every driver the repo's own config names (local and worktree scope), mirroring
# gitrepo.driverOverrides. Plain (non-z) listing: a value embedding a newline can forge a fake
# line, which only adds a spurious pin (fail-safe: never enables a command). Names outside a
# bare token are skipped; git cannot address such a driver by name. Pins ride the
# GIT_CONFIG_COUNT env tier (command-tier precedence, above repo config), so the caller's argv
# stays verbatim.
#
# A driver name may itself contain "=" (subsection a=b in filter.a=b.clean): splitting the
# listing line at the first "=" would truncate the key there and let that driver's command run.
# Try every "=" split instead and pin at the first whose key ends in a known driver suffix; a
# wrong split at worst adds a spurious pin. The pins file is tab-separated for the same reason
# (key may contain "=").
tab=$(printf '\t')
# mktemp (0600, O_EXCL): the pins file feeds the exec'd git's env config, so a predictable name
# is a symlink pre-plant that would truncate a victim file and feed attacker lines in.
pins_file=$(mktemp "$tmp_root/sortie-git-safe.XXXXXX") || exit 99
trap 'rm -f "$pins_file"' EXIT HUP INT TERM
while IFS= read -r line; do
  case $line in
    local"$tab"* | worktree"$tab"*) ;;
    *) continue ;;
  esac
  rest_kv=${line#*"$tab"}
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
      "" | *[!A-Za-z0-9._=-]*) ;;
      *)
        case $key in
          filter.*.clean | filter.*.smudge | diff.*.textconv)
            printf '%s\tcat\n' "$key"
            break
            ;;
          filter.*.process | diff.*.command | merge.*.driver)
            printf '%s\t\n' "$key"
            break
            ;;
          *) ;;
        esac
        ;;
    esac
    prefix="$key="
    rest_kv=$after
  done
done > "$pins_file" <<EOF
$listing
EOF
sort -u -o "$pins_file" "$pins_file"
i=0
while IFS="$tab" read -r k v; do
  [ -n "$k" ] || continue
  # The variable name is a fixed prefix and a counter; k and v are only ever values, never
  # parsed as shell.
  export "GIT_CONFIG_KEY_$i=$k" "GIT_CONFIG_VALUE_$i=$v"
  i=$((i + 1))
done < "$pins_file"
rm -f "$pins_file"
trap - EXIT HUP INT TERM
if [ "$i" -gt 0 ]; then
  GIT_CONFIG_COUNT=$i
  export GIT_CONFIG_COUNT
fi

# diff.external cannot be unset by -c (an empty value is run as a command), so the commands that
# run it get --no-ext-diff right after the subcommand; any other command that reaches it fails.
sub=""
j=0
for a in "$@"; do
  if [ "$j" -eq "$n" ]; then
    sub=$a
    break
  fi
  j=$((j + 1))
done
case $sub in
  diff | log | show | whatchanged)
    total=$#
    j=0
    while [ "$j" -lt "$total" ]; do
      a=$1
      shift
      set -- "$@" "$a"
      [ "$j" -eq "$n" ] && set -- "$@" --no-ext-diff
      j=$((j + 1))
    done
    ;;
  *) ;;
esac
exec "$real_git" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" "$@"
