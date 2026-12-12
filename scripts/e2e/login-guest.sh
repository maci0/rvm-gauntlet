#!/bin/bash
set -euo pipefail

read -r kernel_args < /proc/cmdline
if [[ " $kernel_args " != *" sortie_login_test=1 "* ]]; then
    echo 'This helper runs only in the login test VM' >&2
    exit 2
fi

sortie='/usr/bin/sortie % test'
state=/home/tester/'state % test'
id=20261212-120000
plan=$state/sortie/supervisor/$id
unit='sortie-supervisor.service'

if [[ ${1:-} == control ]]; then
    if systemctl is-active --quiet user@1000.service || [[ -e /var/lib/systemd/linger/tester ]]; then
        echo 'Test user manager already active or lingering' >&2
        exit 1
    fi
    marker=/home/tester/registered
    phase=REGISTER
    if [[ -e $marker ]]; then
        marker=/home/tester/restored
        phase=RESTORE
    fi
    systemctl start --no-block login-test-getty.service
    for ((i = 0; i < 150; i++)); do
        [[ -e $marker ]] && break
        sleep 0.2
    done
    if [[ -e $marker ]]; then
        printf 'SORTIE LOGIN %s PASS\n' "$phase"
    else
        journalctl -b --no-pager -n 120
    fi
    systemctl poweroff
    exit
fi

[[ -n ${XDG_SESSION_ID:-} && ${XDG_RUNTIME_DIR:-} == /run/user/1000 ]]
service=$(loginctl show-session "$XDG_SESSION_ID" -p Service --value)
[[ $service == login ]]
if [[ ! -e $HOME/registered ]]; then
    export XDG_STATE_HOME=$state
    "$sortie" supervisor enable
    systemctl --user is-enabled --quiet "$unit"
    active=$(systemctl --user show -p ActiveState --value "$unit")
    [[ $active == inactive ]]
    umask 077
    mkdir -p "${plan%/*}"
    printf '{}\n' > "$plan"
    status=$("$sortie" supervisor status)
    [[ $status == "$id pending" ]]
    touch "$HOME/registered"
else
    for ((i = 0; i < 100; i++)); do
        if [[ ! -e $plan ]] && systemctl --user is-active --quiet "$unit"; then
            break
        fi
        sleep 0.2
    done
    [[ ! -e $plan ]]
    systemctl --user is-active --quiet "$unit"
    result=$(systemctl --user show -p Result --value "$unit")
    [[ $result == success ]]
    touch "$HOME/restored"
fi
