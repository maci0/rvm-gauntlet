# Compose profile examples

Each manifest targets one workload on an existing SSH worker. Start from the repository root and preview the file for the profile you want.

```sh
sortie help compose
sortie help profile buildkit
sortie compose --file examples/buildkit.yaml config
```

Replace `worker.example.invalid` with your SSH target before applying a manifest. Read the [profile reference](../docs/profiles/README.md) for prerequisites and port forwarding. Stage workspace files on the worker before running BuildKit, Dev Container or Ray. Review the Dev Container configuration and its Compose files for port bindings and lifecycle commands.

Four manifests refer to files in `../sortie-example-env/`. Create that directory outside the checkout and give each file owner-only permissions. Write one literal `NAME=VALUE` line per setting.

| File | Setting |
| --- | --- |
| `code-server.env` | `PASSWORD` for code-server |
| `jupyter.env` | `JUPYTER_TOKEN` for JupyterLab |
| `postgres.env` | `POSTGRES_PASSWORD` for PostgreSQL |
| `vllm.env` | `VLLM_MODEL` with an existing worker model path |

Compose resolves these paths from the invoking directory and requires the files even for a preview. Keep passwords and tokens in the private files. Use `sortie port` to reach a profile's loopback listener over SSH.
