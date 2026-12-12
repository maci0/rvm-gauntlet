#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname -- "${BASH_SOURCE[0]}")/../.."

arch=$(uname -m)
if [[ $# != 1 || ! -r $1 || $arch != x86_64 || ! -f /etc/arch-release ]]; then
    echo "Usage on x86-64 Arch Linux: $0 KERNEL" >&2
    exit 2
fi
kernel=$(realpath -- "$1")
tmp=$(mktemp -d /tmp/sortie-login.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
root=$tmp/root
mkdir -p "$root"/{dev,proc,run,sys,tmp,var/lib,var/log,etc/pam.d,etc/systemd/system,home/tester,usr/{bin,lib,share}}
ln -s usr/bin "$root/bin"
ln -s usr/lib "$root/lib"
ln -s usr/lib "$root/lib64"
ln -s /proc/self/mounts "$root/etc/mtab"
chmod 1777 "$root/tmp"

binaries=(/usr/bin/{bash,agetty,login,systemctl,loginctl,journalctl,mount,umount,mkdir,sleep,touch,dbus-broker,dbus-broker-launch}
    /usr/lib/systemd/{systemd,systemd-executor,systemd-logind,systemd-user-runtime-dir,systemd-journald,systemd-user-sessions,systemd-shutdown}
    /usr/lib/security/pam_{permit,systemd}.so /usr/lib/{libnss_systemd.so.2,libmount.so.1,libkmod.so.2,libseccomp.so.2,libbpf.so.1})
cp --parents -L "${binaries[@]}" "$root"
ldd "${binaries[@]}" > "$tmp/ldd"
if grep -F 'not found' "$tmp/ldd"; then
    exit 1
fi
awk '/=> \/|^[[:space:]]+\// {print $(NF-1)}' "$tmp/ldd" | sort -u > "$tmp/libraries"
# Normalize loader paths through /lib64 and libraries found through RUNPATH.
while IFS= read -r library; do
    cp -L -- "$library" "$root/usr/lib/${library##*/}"
done < "$tmp/libraries"
for library in /usr/lib/systemd/libsystemd-{shared,core}-*.so; do
    cp -L -- "$library" "$root/usr/lib/systemd/"
done
ln -s bash "$root/usr/bin/sh"
units=$root/usr/lib/systemd
mkdir -p "$units/system" "$units/user/sockets.target.wants"
cp -a /usr/lib/systemd/system/{basic,sysinit,sockets,timers,paths,slices,shutdown,umount,final,poweroff}.target \
    /usr/lib/systemd/system/{systemd-poweroff.service,dbus.socket,dbus.service,dbus-broker.service} \
    /usr/lib/systemd/system/{systemd-logind.service,systemd-logind-varlink.socket,systemd-user-sessions.service} \
    /usr/lib/systemd/system/{systemd-journald.service,systemd-journald.socket,systemd-journald-dev-log.socket} \
    /usr/lib/systemd/system/{user.slice,user@.service,user-runtime-dir@.service} "$units/system/"
cp -a /usr/lib/systemd/user/{default,basic,sockets,timers,paths,shutdown,exit}.target \
    /usr/lib/systemd/user/{dbus.socket,dbus.service,dbus-broker.service,session.slice,systemd-exit.service} "$units/user/"
ln -s ../dbus.socket "$units/user/sockets.target.wants/dbus.socket"
cp -a /usr/share/dbus-1 "$root/usr/share/"
printf 'root:x:0:0:root:/root:/bin/bash\ndbus:x:81:81::/:/bin/false\ntester:x:1000:1000::/home/tester:/bin/login-check\n' > "$root/etc/passwd"
printf 'root:x:0:\ndbus:x:81:\ntester:x:1000:\n' > "$root/etc/group"
printf 'passwd: files systemd\ngroup: files systemd\n' > "$root/etc/nsswitch.conf"
printf 'auth required pam_permit.so\naccount required pam_permit.so\nsession required pam_systemd.so\n' > "$root/etc/pam.d/login"
printf 'account required pam_permit.so\nsession required pam_systemd.so\n' > "$root/etc/pam.d/systemd-user"

install -m 755 scripts/e2e/login-guest.sh "$root/usr/bin/login-check"
CGO_ENABLED=0 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOFLAGS=-mod=readonly \
    go build -buildvcs=false -o "$root/usr/bin/sortie % test" ./cmd/sortie

cat > "$root/etc/systemd/system/login-test.target" <<'UNIT'
[Unit]
Requires=basic.target systemd-logind.service
After=basic.target systemd-logind.service
Wants=login-test.service systemd-journald.service systemd-logind-varlink.socket systemd-user-sessions.service
UNIT
cat > "$root/etc/systemd/system/login-test.service" <<'UNIT'
[Unit]
After=basic.target systemd-logind.service
[Service]
ExecStart=/usr/bin/login-check control
StandardOutput=journal+console
StandardError=inherit
UNIT
cat > "$root/etc/systemd/system/login-test-getty.service" <<'UNIT'
[Service]
ExecStart=/usr/bin/agetty --autologin tester --noreset --noclear - vt100
StandardInput=tty
StandardOutput=tty
TTYPath=/dev/ttyS0
UNIT

truncate -s 384M "$tmp/disk"
fakeroot bash -euc 'chown -Rh 0:0 "$1"; chown 1000:1000 "$1/home/tester"; mkfs.ext4 -q -F -d "$1" "$2"' \
    _ "$root" "$tmp/disk"

for phase in REGISTER RESTORE; do
    log=$tmp/$phase.log
    if ! timeout -k 5s 90s qemu-system-x86_64 -accel kvm -cpu host -m 768M \
        -no-reboot -nodefaults -display none -serial stdio -nic none \
        -kernel "$kernel" -drive "file=$tmp/disk,format=raw,if=virtio" \
        -append 'root=/dev/vda rw console=ttyS0 init=/usr/lib/systemd/systemd systemd.unit=login-test.target sortie_login_test=1 systemd.show_status=auto panic=1' \
        </dev/null > "$log" 2>&1 || ! grep -Fq "SORTIE LOGIN $phase PASS" "$log"; then
        cat "$log" >&2
        exit 1
    fi
    printf 'SORTIE LOGIN %s PASS\n' "$phase"
done
