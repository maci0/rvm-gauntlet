# Provenance

| Date | Change | Why | Evidence | Asked by | Verified |
|---|---|---|---|---|---|
| 2026-12-07 | Go rewrite: pluggable backends (grok, agy, ssh), session dirs `~/.rvm/ID`, rollback, `status`, `wait`, `pull`, `doctor`, `update`, `version`, log kept on `rm` | replaces the bash prototype; single binary | `internal/`, `make check` | maintainer | ssh backend end to end against localhost; grok launch, wait, status, rm; unit tests |
| 2026-12-07 | tmux targets quoted in remote commands | zsh login shells expand `=word`; `status` reported `gone` for a live run | `internal/cli/cli.go` `tmuxTarget` | found in e2e | rerun against a zsh login shell |
| 2026-12-07 | `run.sh` adds `--sandbox-write`/`--log` only for review runs | `gauntlet version` exited 2: "--sandbox-write does not apply to 'gauntlet version'" | `internal/remote/run.sh`, `TestRunScriptSubcommand` | found in e2e | unit test, e2e |
| 2026-12-07 | ssh transport asks only for host key types recorded in known_hosts | x/crypto knownhosts reported a key mismatch for a host recorded with another key type | `internal/vm/vm.go` `knownHosts` | found in e2e | `doctor --rvm-backend=ssh --rvm-host=localhost` |
