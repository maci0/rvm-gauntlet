# Automatic supervisor startup at login

Run from the checkout on x86-64 Arch Linux with readable KVM access, QEMU,
fakeroot, e2fsprogs, systemd, dbus-broker, the repository Go toolchain and
cached Go modules. Supply a trusted x86-64 kernel with built-in virtio PCI,
virtio block and ext4 support.

```sh
scripts/e2e/login.sh /boot/vmlinuz-linux
```

The runner builds Sortie and a temporary ext4 guest disk from local binaries.
QEMU runs without a network interface or host filesystem shares. The runner
boots the guest twice, allows up to 90 seconds per boot and prints the guest
console on failure. It discards the disk and logs on exit.

On both boots, the guest checks that the test user's systemd manager is
inactive and lingering is disabled before a serial getty logs in through PAM.
On the first boot, `sortie supervisor enable` registers the unit. The test
verifies that the unit is enabled and inactive and that a seeded monitor plan
is pending. On the second boot, the test checks that the generated unit ran
successfully and the plan disappeared. The plan refers to an absent session,
so removing it proves the monitor ran without needing a remote workload.
The executable and custom state paths contain spaces and a percent sign to
exercise systemd quoting and state-directory propagation.
