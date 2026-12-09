#!/usr/bin/env bash
# Runs on the machine at launch, after the vars file, scripts, binaries and keys are in
# ~/.sortie/<id> (safe to re-run after an ambiguous failure). Prepares the checkout and starts
# run.sh in tmux session sortie-<id>.
set -euo pipefail
# shellcheck source=/dev/null # vars is rendered per session by sortie
. "$(dirname "$0")/vars"

# Re-running setup.sh (a launch retry after an ambiguous failure) must converge, not start
# gauntlet twice: a live tmux session, or an exit-code from a finished run, means this
# session already launched. Without this guard a rerun after tmux died would re-run the
# whole gauntlet run — duplicate commits, pushes and review passes. The guard runs before
# the tool probes below: on a retry the machine is the one that launched, so missing tools
# (or a PATH stripped by the retry shell) must not turn a converged no-op into a failure,
# and tmux/git/curl are only needed to start a fresh run. The has-session probe needs tmux
# on PATH; without it the exit-code check alone decides, which is the same answer for a
# finished run and a safe fall-through for a live one (the launch below then fails loudly
# on the missing tool instead of silently converging on a dead session).
if [ -e "$D/exit-code" ] || { command -v tmux >/dev/null && tmux has-session -t "=sortie-$ID" 2>/dev/null; }; then
  exit 0
fi

for t in git tmux curl; do
  command -v "$t" >/dev/null || { echo "missing on this machine: $t" >&2; exit 1; }
done
# SHA-256 capability, not name: GNU sha256sum on Linux, BSD `shasum -a 256` on stock macOS.
if command -v sha256sum >/dev/null; then
  sha256() { sha256sum "$@"; }
elif command -v shasum >/dev/null; then
  sha256() { shasum -a 256 "$@"; }
else
  echo "missing on this machine: sha256sum (or shasum)" >&2; exit 1
fi

# Only linux/x86_64 is supported: gauntlet/microagent binaries are linux_amd64 and grok
# provides /workspace on x86_64, so an arm64 ssh server must fail loudly before any
# clone/fetch/configure side-effects, not after them.
host_platform=$(uname -sm)
case "$host_platform" in
  "Linux x86_64") ;;
  *) echo "this machine is $host_platform; only Linux x86_64 is supported (gauntlet/microagent are linux_amd64)" >&2; exit 1 ;;
esac

# WORKDIR is rm -rf'd below before publishing a fresh clone, so refuse anything
# but the two shapes the launcher provisions: Grok's fixed /workspace, or this
# session's ~/.sortie/<id>/<repo> checkout. A vars file naming "/", "~" or a broad
# path must never reach the rm; a ".." component would climb out of the session dir.
workdir_safe=""
case "$WORKDIR" in
  */.. | */../*) ;;
  /workspace | "$HOME"/.sortie/"$ID"/*) workdir_safe=1 ;;
  *) ;;
esac
if [ -z "$workdir_safe" ]; then
  echo "refusing unsafe WORKDIR: $WORKDIR" >&2
  exit 1
fi

# The deploy key is used through core.sshCommand under host alias sortie-github: a cloud VM's gitconfig
# rewrites github.com URLs to a short-lived token, and the alias matches none of those rewrites.
GIT_SSH="ssh -i $D/deploy_key -o IdentitiesOnly=yes -o UserKnownHostsFile=$D/known_hosts -o HostKeyAlias=github.com -o HostName=github.com -o User=git"
if [ ! -d "$WORKDIR/.git" ]; then
  # Clone into a per-process temp beside the destination and rename into
  # place: two racing setup.sh runs (launch retry after an ambiguous
  # failure) cloning straight to $WORKDIR make the loser fail with
  # "destination path already exists" — and rollback then wipes the
  # winner's good checkout. The temp is whole or absent; the rename
  # publishes it atomically, and a rerun that finds .git present (the
  # winner's) skips cloning entirely. The temp lives inside $D (same
  # filesystem as $WORKDIR for every backend) and is removed on failure
  # via the trap, so it cannot accumulate unbounded.
  clone_tmp=$(mktemp -d "$D/clone-XXXXXX")
  trap 'rm -rf "$clone_tmp"' EXIT
  if [ -n "$HAVE_KEY" ]; then
    git -c core.sshCommand="$GIT_SSH" clone -q --branch "$BRANCH" "git@sortie-github:$REPO.git" "$clone_tmp/repo"
  else
    git clone -q --branch "$BRANCH" "https://github.com/$REPO.git" "$clone_tmp/repo"
  fi
  # Publish only if still absent: a racer that won meanwhile keeps its
  # checkout (same repo/branch); ours is discarded by the trap. A complete
  # clone is kept; anything else in $WORKDIR is debris from a clone killed
  # halfway, so clear it before publishing instead of nesting the checkout
  # inside it. Retention is bounded: the debris is one checkout's worth.
  # Claim $WORKDIR with mkdir (atomic: exactly one racer succeeds) and
  # move the clone's top-level entries in (moved whole, .git first so a
  # racing reader converges on the winner the moment it lands). A plain
  # mv of the clone onto $WORKDIR nests inside the winner's directory
  # when it already exists — exits 0 while burying our clone at
  # $WORKDIR/repo/.git, junk the winner's run could commit — and rm -rf
  # before it could delete a winner's fresh checkout in the gap. The
  # loser polls briefly for the winner's .git (per-entry renames, far
  # inside the poll) and only a still-absent .git is debris, cleared
  # for one retry of the claim.
  if [ ! -d "$WORKDIR/.git" ]; then
    mkdir -p "$(dirname "$WORKDIR")"
    publish_clone() {
      mv "$clone_tmp/repo/.git" "$WORKDIR/.git" 2>/dev/null || [ -d "$WORKDIR/.git" ]
      for entry in "$clone_tmp"/repo/* "$clone_tmp"/repo/.[!.]* "$clone_tmp"/repo/..?*; do
        [ -e "$entry" ] || continue
        mv "$entry" "$WORKDIR/" 2>/dev/null || [ -e "$WORKDIR/$(basename "$entry")" ]
      done
    }
    if mkdir "$WORKDIR" 2>/dev/null; then
      publish_clone
    elif [ ! -d "$WORKDIR/.git" ]; then
      for _ in 1 2 3 4 5 6 7 8 9 10; do
        [ -d "$WORKDIR/.git" ] && break
        sleep 0.1
      done
      if [ ! -d "$WORKDIR/.git" ]; then
        rm -rf "$WORKDIR"
        if mkdir "$WORKDIR" 2>/dev/null; then
          publish_clone
        fi
      fi
    fi
    unset -f publish_clone
  fi
  rm -rf "$clone_tmp"
  trap - EXIT
fi
cd "$WORKDIR"
re=${REPO//./\\.}
remote_url=$(git remote get-url origin)
grep -qE "github\.com[:/]$re(\.git)?/?$|sortie-github:$re\.git$" <<<"$remote_url" ||
  { echo "$WORKDIR is not a clone of $REPO" >&2; exit 1; }
if [ -n "$HAVE_KEY" ]; then
  git remote set-url origin "git@sortie-github:$REPO.git"
  git config core.sshCommand "$GIT_SSH"
fi
git fetch -q origin "$BRANCH"
git checkout -q "$BRANCH"
git config user.name "$GN"
git config user.email "$GE"
# Cloud VMs sign every commit with the provider's own key (global commit.gpgsign), which
# GitHub shows as Unverified under the user's name: commits from the run go out unsigned.
git config commit.gpgsign false
git config tag.gpgsign false

# Zig projects: install the version build.zig.zon asks for, checksum-verified, shared across sessions.
zig_v=$(sed -n 's/.*minimum_zig_version *= *"\([^"]*\)".*/\1/p' build.zig.zon 2>/dev/null || true)
# build.zig.zon is repo-controlled and zig_v becomes a path component and curl/jq inputs:
# accept only a plain version token, never ../.., leading dashes, or shell/URL metacharacters.
case $zig_v in
  ""|*[!0-9A-Za-z._-]*|.*) zig_v= ;;
  *) ;;
esac
if [ -n "$zig_v" ]; then
  # build.zig.zon is repo-controlled input; the version becomes a path under
  # ~/.sortie/zig/ and a symlink target. Reject anything but a plain version.
  case $zig_v in
    *[!0-9A-Za-z._-]*|.*|*..*) echo "build.zig.zon: bad minimum_zig_version: $zig_v" >&2; exit 1 ;;
    *) ;;
  esac
  z=$HOME/.sortie/zig/$zig_v
  if [ ! -x "$z/zig" ]; then
    command -v jq >/dev/null || { echo "build.zig.zon wants Zig $zig_v; installing it needs jq" >&2; exit 1; }
    command -v xz >/dev/null || { echo "build.zig.zon wants Zig $zig_v; installing it needs xz" >&2; exit 1; }
    # Pin the index fetch to ziglang.org (no redirect to another host: the
    # index supplies the tarball URL + shasum below, so a redirect to an
    # attacker host would defeat the URL/digest checks after it).
    idx=$(curl -fsS --proto '=https' --tlsv1.2 -m 60 https://ziglang.org/download/index.json)
    # Capability probe, not a hardcoded index key: map uname onto ziglang.org's
    # index keys and fail loudly on an unknown arch/OS. This host is already
    # gated to Linux x86_64 above (gauntlet/microagent are linux_amd64), so only
    # x86_64-linux is reachable; the probe stays so a future loosening of that
    # gate fails here with a clear message instead of fetching a wrong tarball.
    host_arch=$(uname -m)
    case $host_arch in
      x86_64|amd64) zig_arch=x86_64 ;;
      *) echo "unsupported machine architecture: $host_arch" >&2; exit 1 ;;
    esac
    zig_os=$(uname -s)
    case $zig_os in
      Linux) zig_os=linux ;;
      *) echo "unsupported machine OS: $zig_os" >&2; exit 1 ;;
    esac
    zig_key="$zig_arch-$zig_os"
    url=$(jq -r --arg v "$zig_v" --arg k "$zig_key" '.[$v][$k].tarball' <<<"$idx")
    sha=$(jq -r --arg v "$zig_v" --arg k "$zig_key" '.[$v][$k].shasum' <<<"$idx")
    if [ "$url" = null ] || [ "$url" = "" ]; then echo "ziglang.org has no Zig $zig_v for $zig_key" >&2; exit 1; fi
    # The index is remote input: pin the fetch to ziglang.org over https and require
    # a 64-hex digest, so a poisoned/malformed entry cannot point curl at another
    # host (or a leading-dash URL curl reads as a flag) or feed sha256sum -c a
    # crafted "<...>  <file>" line whose file side escapes $zig_tar.
    case $url in
      https://ziglang.org/*) ;;
      *) echo "ziglang.org sent a non-ziglang.org tarball URL for $zig_v: $url" >&2; exit 1 ;;
    esac
    case $sha in
      ????????????????????????????????????????????????????????????????) ;;
      *) echo "ziglang.org sent a malformed shasum for $zig_v" >&2; exit 1 ;;
    esac
    case $sha in
      *[!0-9a-f]*) echo "ziglang.org sent a non-hex shasum for $zig_v" >&2; exit 1 ;;
      *) ;;
    esac
    # Per-process temp names: a racing rerun (retry after an ambiguous
    # failure) shares $D and $HOME/.sortie/zig with this run. Fixed
    # zig.tar.xz names interleaved the two downloads - one run's rm -rf
    # deleted the other's tree mid-install. Unique temps make each
    # install whole; temps are removed below (and on any failure via
    # the trap), so reruns cannot accumulate unbounded files - at most
    # one per in-flight install.
    mkdir -p "$HOME/.sortie/zig"
    # XXXXXX last, with the suffix appended after: BSD mktemp rejects a
    # template whose Xs are not at the end, GNU accepts both spellings.
    zig_tar="$(mktemp "$D/zig-XXXXXX").tar.xz"
    zig_tmpdir=$(mktemp -d "$HOME/.sortie/zig/.install-XXXXXX")
    trap 'rm -rf "$zig_tmpdir" "$zig_tar"' EXIT
    curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -m 300 -o "$zig_tar" "$url"
    # sha256sum -c reads GNU mode chars; shasum prints "<hash>  <file>" in the same format.
    # No --quiet: BSD shasum -c rejects unknown options, and the check's output lands in the
    # launch log either way, so silence buys nothing.
    echo "$sha  $zig_tar" | sha256 -c -
    # Listing gate before extraction: the tarball is checksum-pinned, but a
    # poisoned index entry naming a different ziglang.org object could still
    # carry absolute/parent members, or a symlink/hardlink whose target
    # escapes $zig_tmpdir (a later member written through such a link lands
    # outside on tar builds without GNU's built-in guard). Refuse absolute
    # or parent members, and link entries (verbose listing: tar -t shows
    # links as plain paths) whose resolved target leaves the extraction
    # tree; internal relative links a Zig tarball legitimately carries
    # stay allowed. --strip-components=1 drops the top dir, so a member
    # pkg/a/b resolves to a/b under $zig_tmpdir: its link target is
    # resolved against pkg/a, and anything reaching pkg/.. escapes.
    bad_entry=""
    zig_listing=$(tar -tJf "$zig_tar")
    while IFS= read -r entry; do
      case $entry in
        /*|../*|*/../*|*/..) bad_entry=$entry; break ;;
        *) ;;
      esac
    done <<EOF
$zig_listing
EOF
    if [ -n "$bad_entry" ]; then
      echo "ziglang.org tarball for $zig_v lists unsafe entry: $bad_entry" >&2
      exit 1
    fi
    while IFS= read -r ventry; do
      case $ventry in
        l*|h*) ;;
        *) continue ;;
      esac
      link_target=$(printf '%s' "$ventry" | sed -n 's/.* -> //p')
      case $link_target in
        /*) bad_entry=$ventry; break ;;
        *) ;;
      esac
      # Strip " -> target" first: in a verbose line the last field is the
      # target, not the member name.
      link_name=$(printf '%s' "$ventry" | sed 's/ -> .*//' | awk '{print $NF}')
      # link_name is pkg/<path>; resolve target from pkg/<path>/..
      # A target that climbs past pkg/ (.. count exceeding the member's
      # depth below pkg/) escapes $zig_tmpdir.
      depth=$(printf '%s' "$link_name" | awk -F/ '{print NF-2}')
      ups=$(printf '%s' "$link_target" | tr '/' '\n' | grep -c '^\.\.$' || true)
      if [ "$ups" -gt "$depth" ]; then bad_entry=$ventry; break; fi
    done <<EOF
$(tar -tvJf "$zig_tar" || true)
EOF
    if [ -n "$bad_entry" ]; then
      echo "ziglang.org tarball for $zig_v lists escaping link: $bad_entry" >&2
      exit 1
    fi
    tar -xJf "$zig_tar" -C "$zig_tmpdir" --strip-components=1 --no-same-owner --no-same-permissions
    # Publish by renaming into place only if still absent; a racer that
    # lost keeps the winner's install (same checksum-verified content).
    if [ ! -x "$z/zig" ]; then
      mv "$zig_tmpdir" "$z" 2>/dev/null || [ -x "$z/zig" ] || { echo "failed to install Zig $zig_v into $z" >&2; exit 1; }
    fi
    rm -rf "$zig_tmpdir" "$zig_tar"
    trap - EXIT
  fi
  ln -sf "$z/zig" "$D/bin/zig"
  mkdir -p "$HOME/.cache/zig"
fi

# A racing rerun may have started the session between the guard above and
# here; tmux then refuses the duplicate name. That session is the launch
# this rerun wanted, so convergence is success, not failure (run.sh's own
# one-shot guard is the second line of defence).
if ! tmux new-session -d -s "sortie-$ID" -x 200 -y 50 "$D/run.sh" 2>/dev/null; then
  tmux has-session -t "=sortie-$ID" 2>/dev/null || exit 1
fi
