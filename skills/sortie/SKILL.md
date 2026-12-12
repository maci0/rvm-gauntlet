---
name: sortie
description: Use the Sortie CLI to launch remote workloads, inspect sessions, manage fleets or collect results.
---

Start with `sortie --help`, then `sortie COMMAND --help`. For launch choices use `sortie help profile NAME`, `sortie help backend NAME` or `sortie help rendezvous NAME`.

- Check prerequisites with `sortie doctor --help`. Preview launches with `sortie run --dry-run PROFILE`.
- For automation, check `sortie schema COMMAND` and put `-o json` before the command. Save the session ID and target it explicitly.
- Use `sortie health ID` for readiness and `sortie logs --help` for diagnostics. Collect needed results before `sortie rm ID`.
- Pass secrets through an env file or named environment variables. Keep values out of arguments and logs.
