# Profile locks

Run `sortie lock bench` and copy its `profile_lock` line into the service that uses `profile: bench`. Commit the manifest so other launchers can verify the same profile content.

```sh
sortie lock bench
sortie lock ./scripts/worker.sh
sortie -o json lock paseo
```

For a custom profile, pass the script path. Sortie resolves it from the current directory, as Compose does. The command reads local content and emits either a YAML field or a JSON object with a single `profile_lock` field.

The lowercase SHA-256 digest covers the profile name, a NUL byte, and the exact script bytes. Custom profiles use the name `custom`. Built-in profiles use their embedded scripts from the running Sortie executable. Compose checks the lock when it reads the service and again before launching, against the bytes it will upload. A mismatch blocks launch. Restore the locked script or use a Sortie build with the matching profile. Regenerate the lock after reviewing an intentional change.

Use `lock` for local dependencies such as setup files. For Gauntlet, use `versions` to pin release tags for Gauntlet and microagent. Shell has no script to lock. A profile lock covers the script itself. Pin images and external dependencies separately when available. The Paseo script continues to resolve the latest stable fork release on the worker.

[Reproducible workers](environments.md)
