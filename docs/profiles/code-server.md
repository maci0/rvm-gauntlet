# code-server

Put `code-server` on the worker's PATH and set `PASSWORD` in a private env file. code-server listens on IPv4 loopback with password authentication.

```sh
sortie run --backend=ssh --host=worker --env-file editor.env -d --name editor code-server
sortie port editor 8080:8080
```

Open `http://127.0.0.1:8080` and enter the password. No positional arguments. To change the remote port, set `CODE_SERVER_PORT` in the env file and update the tunnel.

The editor opens the profile working directory and stores settings in its `code-server-data` subdirectory. Put `--workdir` before the profile name to open an existing worker directory. Save session-local files before removing the session.
