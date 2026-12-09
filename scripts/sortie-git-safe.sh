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
pins_file=$(mktemp "$tmp_root/sortie-git-safe.XXXXXX") || exit 99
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
  # Direct assignment via a case dispatch, never eval: k comes from the
  # repo's own git config listing, and eval would re-parse it as shell
  # code ($, backticks, quotes) even though the driver-name validation
  # above currently restricts it to a bare token. The dispatch names
  # only the fixed slots below; an index past the last slot stops
  # pinning extra drivers rather than inventing a name dynamically.
  # Slots are capped at 63 pins (GIT_CONFIG_COUNT has no documented
  # small limit; 64 slots bound the wrapper's own surface).
  case $i in
    0) GIT_CONFIG_KEY_0=$k; GIT_CONFIG_VALUE_0=$v; export GIT_CONFIG_KEY_0 GIT_CONFIG_VALUE_0 ;;
    1) GIT_CONFIG_KEY_1=$k; GIT_CONFIG_VALUE_1=$v; export GIT_CONFIG_KEY_1 GIT_CONFIG_VALUE_1 ;;
    2) GIT_CONFIG_KEY_2=$k; GIT_CONFIG_VALUE_2=$v; export GIT_CONFIG_KEY_2 GIT_CONFIG_VALUE_2 ;;
    3) GIT_CONFIG_KEY_3=$k; GIT_CONFIG_VALUE_3=$v; export GIT_CONFIG_KEY_3 GIT_CONFIG_VALUE_3 ;;
    4) GIT_CONFIG_KEY_4=$k; GIT_CONFIG_VALUE_4=$v; export GIT_CONFIG_KEY_4 GIT_CONFIG_VALUE_4 ;;
    5) GIT_CONFIG_KEY_5=$k; GIT_CONFIG_VALUE_5=$v; export GIT_CONFIG_KEY_5 GIT_CONFIG_VALUE_5 ;;
    6) GIT_CONFIG_KEY_6=$k; GIT_CONFIG_VALUE_6=$v; export GIT_CONFIG_KEY_6 GIT_CONFIG_VALUE_6 ;;
    7) GIT_CONFIG_KEY_7=$k; GIT_CONFIG_VALUE_7=$v; export GIT_CONFIG_KEY_7 GIT_CONFIG_VALUE_7 ;;
    8) GIT_CONFIG_KEY_8=$k; GIT_CONFIG_VALUE_8=$v; export GIT_CONFIG_KEY_8 GIT_CONFIG_VALUE_8 ;;
    9) GIT_CONFIG_KEY_9=$k; GIT_CONFIG_VALUE_9=$v; export GIT_CONFIG_KEY_9 GIT_CONFIG_VALUE_9 ;;
    10) GIT_CONFIG_KEY_10=$k; GIT_CONFIG_VALUE_10=$v; export GIT_CONFIG_KEY_10 GIT_CONFIG_VALUE_10 ;;
    11) GIT_CONFIG_KEY_11=$k; GIT_CONFIG_VALUE_11=$v; export GIT_CONFIG_KEY_11 GIT_CONFIG_VALUE_11 ;;
    12) GIT_CONFIG_KEY_12=$k; GIT_CONFIG_VALUE_12=$v; export GIT_CONFIG_KEY_12 GIT_CONFIG_VALUE_12 ;;
    13) GIT_CONFIG_KEY_13=$k; GIT_CONFIG_VALUE_13=$v; export GIT_CONFIG_KEY_13 GIT_CONFIG_VALUE_13 ;;
    14) GIT_CONFIG_KEY_14=$k; GIT_CONFIG_VALUE_14=$v; export GIT_CONFIG_KEY_14 GIT_CONFIG_VALUE_14 ;;
    15) GIT_CONFIG_KEY_15=$k; GIT_CONFIG_VALUE_15=$v; export GIT_CONFIG_KEY_15 GIT_CONFIG_VALUE_15 ;;
    16) GIT_CONFIG_KEY_16=$k; GIT_CONFIG_VALUE_16=$v; export GIT_CONFIG_KEY_16 GIT_CONFIG_VALUE_16 ;;
    17) GIT_CONFIG_KEY_17=$k; GIT_CONFIG_VALUE_17=$v; export GIT_CONFIG_KEY_17 GIT_CONFIG_VALUE_17 ;;
    18) GIT_CONFIG_KEY_18=$k; GIT_CONFIG_VALUE_18=$v; export GIT_CONFIG_KEY_18 GIT_CONFIG_VALUE_18 ;;
    19) GIT_CONFIG_KEY_19=$k; GIT_CONFIG_VALUE_19=$v; export GIT_CONFIG_KEY_19 GIT_CONFIG_VALUE_19 ;;
    20) GIT_CONFIG_KEY_20=$k; GIT_CONFIG_VALUE_20=$v; export GIT_CONFIG_KEY_20 GIT_CONFIG_VALUE_20 ;;
    21) GIT_CONFIG_KEY_21=$k; GIT_CONFIG_VALUE_21=$v; export GIT_CONFIG_KEY_21 GIT_CONFIG_VALUE_21 ;;
    22) GIT_CONFIG_KEY_22=$k; GIT_CONFIG_VALUE_22=$v; export GIT_CONFIG_KEY_22 GIT_CONFIG_VALUE_22 ;;
    23) GIT_CONFIG_KEY_23=$k; GIT_CONFIG_VALUE_23=$v; export GIT_CONFIG_KEY_23 GIT_CONFIG_VALUE_23 ;;
    24) GIT_CONFIG_KEY_24=$k; GIT_CONFIG_VALUE_24=$v; export GIT_CONFIG_KEY_24 GIT_CONFIG_VALUE_24 ;;
    25) GIT_CONFIG_KEY_25=$k; GIT_CONFIG_VALUE_25=$v; export GIT_CONFIG_KEY_25 GIT_CONFIG_VALUE_25 ;;
    26) GIT_CONFIG_KEY_26=$k; GIT_CONFIG_VALUE_26=$v; export GIT_CONFIG_KEY_26 GIT_CONFIG_VALUE_26 ;;
    27) GIT_CONFIG_KEY_27=$k; GIT_CONFIG_VALUE_27=$v; export GIT_CONFIG_KEY_27 GIT_CONFIG_VALUE_27 ;;
    28) GIT_CONFIG_KEY_28=$k; GIT_CONFIG_VALUE_28=$v; export GIT_CONFIG_KEY_28 GIT_CONFIG_VALUE_28 ;;
    29) GIT_CONFIG_KEY_29=$k; GIT_CONFIG_VALUE_29=$v; export GIT_CONFIG_KEY_29 GIT_CONFIG_VALUE_29 ;;
    30) GIT_CONFIG_KEY_30=$k; GIT_CONFIG_VALUE_30=$v; export GIT_CONFIG_KEY_30 GIT_CONFIG_VALUE_30 ;;
    31) GIT_CONFIG_KEY_31=$k; GIT_CONFIG_VALUE_31=$v; export GIT_CONFIG_KEY_31 GIT_CONFIG_VALUE_31 ;;
    32) GIT_CONFIG_KEY_32=$k; GIT_CONFIG_VALUE_32=$v; export GIT_CONFIG_KEY_32 GIT_CONFIG_VALUE_32 ;;
    33) GIT_CONFIG_KEY_33=$k; GIT_CONFIG_VALUE_33=$v; export GIT_CONFIG_KEY_33 GIT_CONFIG_VALUE_33 ;;
    34) GIT_CONFIG_KEY_34=$k; GIT_CONFIG_VALUE_34=$v; export GIT_CONFIG_KEY_34 GIT_CONFIG_VALUE_34 ;;
    35) GIT_CONFIG_KEY_35=$k; GIT_CONFIG_VALUE_35=$v; export GIT_CONFIG_KEY_35 GIT_CONFIG_VALUE_35 ;;
    36) GIT_CONFIG_KEY_36=$k; GIT_CONFIG_VALUE_36=$v; export GIT_CONFIG_KEY_36 GIT_CONFIG_VALUE_36 ;;
    37) GIT_CONFIG_KEY_37=$k; GIT_CONFIG_VALUE_37=$v; export GIT_CONFIG_KEY_37 GIT_CONFIG_VALUE_37 ;;
    38) GIT_CONFIG_KEY_38=$k; GIT_CONFIG_VALUE_38=$v; export GIT_CONFIG_KEY_38 GIT_CONFIG_VALUE_38 ;;
    39) GIT_CONFIG_KEY_39=$k; GIT_CONFIG_VALUE_39=$v; export GIT_CONFIG_KEY_39 GIT_CONFIG_VALUE_39 ;;
    40) GIT_CONFIG_KEY_40=$k; GIT_CONFIG_VALUE_40=$v; export GIT_CONFIG_KEY_40 GIT_CONFIG_VALUE_40 ;;
    41) GIT_CONFIG_KEY_41=$k; GIT_CONFIG_VALUE_41=$v; export GIT_CONFIG_KEY_41 GIT_CONFIG_VALUE_41 ;;
    42) GIT_CONFIG_KEY_42=$k; GIT_CONFIG_VALUE_42=$v; export GIT_CONFIG_KEY_42 GIT_CONFIG_VALUE_42 ;;
    43) GIT_CONFIG_KEY_43=$k; GIT_CONFIG_VALUE_43=$v; export GIT_CONFIG_KEY_43 GIT_CONFIG_VALUE_43 ;;
    44) GIT_CONFIG_KEY_44=$k; GIT_CONFIG_VALUE_44=$v; export GIT_CONFIG_KEY_44 GIT_CONFIG_VALUE_44 ;;
    45) GIT_CONFIG_KEY_45=$k; GIT_CONFIG_VALUE_45=$v; export GIT_CONFIG_KEY_45 GIT_CONFIG_VALUE_45 ;;
    46) GIT_CONFIG_KEY_46=$k; GIT_CONFIG_VALUE_46=$v; export GIT_CONFIG_KEY_46 GIT_CONFIG_VALUE_46 ;;
    47) GIT_CONFIG_KEY_47=$k; GIT_CONFIG_VALUE_47=$v; export GIT_CONFIG_KEY_47 GIT_CONFIG_VALUE_47 ;;
    48) GIT_CONFIG_KEY_48=$k; GIT_CONFIG_VALUE_48=$v; export GIT_CONFIG_KEY_48 GIT_CONFIG_VALUE_48 ;;
    49) GIT_CONFIG_KEY_49=$k; GIT_CONFIG_VALUE_49=$v; export GIT_CONFIG_KEY_49 GIT_CONFIG_VALUE_49 ;;
    50) GIT_CONFIG_KEY_50=$k; GIT_CONFIG_VALUE_50=$v; export GIT_CONFIG_KEY_50 GIT_CONFIG_VALUE_50 ;;
    51) GIT_CONFIG_KEY_51=$k; GIT_CONFIG_VALUE_51=$v; export GIT_CONFIG_KEY_51 GIT_CONFIG_VALUE_51 ;;
    52) GIT_CONFIG_KEY_52=$k; GIT_CONFIG_VALUE_52=$v; export GIT_CONFIG_KEY_52 GIT_CONFIG_VALUE_52 ;;
    53) GIT_CONFIG_KEY_53=$k; GIT_CONFIG_VALUE_53=$v; export GIT_CONFIG_KEY_53 GIT_CONFIG_VALUE_53 ;;
    54) GIT_CONFIG_KEY_54=$k; GIT_CONFIG_VALUE_54=$v; export GIT_CONFIG_KEY_54 GIT_CONFIG_VALUE_54 ;;
    55) GIT_CONFIG_KEY_55=$k; GIT_CONFIG_VALUE_55=$v; export GIT_CONFIG_KEY_55 GIT_CONFIG_VALUE_55 ;;
    56) GIT_CONFIG_KEY_56=$k; GIT_CONFIG_VALUE_56=$v; export GIT_CONFIG_KEY_56 GIT_CONFIG_VALUE_56 ;;
    57) GIT_CONFIG_KEY_57=$k; GIT_CONFIG_VALUE_57=$v; export GIT_CONFIG_KEY_57 GIT_CONFIG_VALUE_57 ;;
    58) GIT_CONFIG_KEY_58=$k; GIT_CONFIG_VALUE_58=$v; export GIT_CONFIG_KEY_58 GIT_CONFIG_VALUE_58 ;;
    59) GIT_CONFIG_KEY_59=$k; GIT_CONFIG_VALUE_59=$v; export GIT_CONFIG_KEY_59 GIT_CONFIG_VALUE_59 ;;
    60) GIT_CONFIG_KEY_60=$k; GIT_CONFIG_VALUE_60=$v; export GIT_CONFIG_KEY_60 GIT_CONFIG_VALUE_60 ;;
    61) GIT_CONFIG_KEY_61=$k; GIT_CONFIG_VALUE_61=$v; export GIT_CONFIG_KEY_61 GIT_CONFIG_VALUE_61 ;;
    62) GIT_CONFIG_KEY_62=$k; GIT_CONFIG_VALUE_62=$v; export GIT_CONFIG_KEY_62 GIT_CONFIG_VALUE_62 ;;
    63) GIT_CONFIG_KEY_63=$k; GIT_CONFIG_VALUE_63=$v; export GIT_CONFIG_KEY_63 GIT_CONFIG_VALUE_63 ;;
    *) break ;;
  esac
  i=$((i + 1))
done < "$pins_file"
rm -f "$pins_file"
trap - EXIT HUP INT TERM
if [ "$i" -gt 0 ]; then
  GIT_CONFIG_COUNT=$i
  export GIT_CONFIG_COUNT
fi

exec "$real_git" -c core.fsmonitor=false -c core.pager=cat -c "core.hooksPath=$devnull" -c 'core.sshCommand=ssh -oBatchMode=yes' -c credential.helper= -c protocol.allow=user -c diff.external= -c "core.attributesFile=$devnull" "$@"
