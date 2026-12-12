# JupyterLab

Put JupyterLab's `jupyter-lab` executable on the worker's PATH and connect as an unprivileged user. Set `JUPYTER_TOKEN` to a private token in an env file. The notebook server listens on IPv4 loopback and serves the profile working directory.

```sh
sortie run --backend=ssh --host=worker --env-file notebook.env -d --name lab jupyter
sortie port lab 8888:8888
```

Open `http://127.0.0.1:8888/lab` and enter the token. No positional arguments. To change the remote port, set `JUPYTER_PORT` in the env file and update the tunnel. Put `--workdir` before the profile name to serve an existing worker directory. Save session-local notebooks before removing the session.
