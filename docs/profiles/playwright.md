# Playwright

Put the `playwright` CLI on the worker's PATH and provision the browser binaries and system dependencies beforehand. Use a matching Playwright version on the client. The server listens on IPv4 loopback and grants connected clients browser control without authentication. Use trusted worker and client machines.

```sh
sortie run --backend=ssh --host=worker -d --name browser playwright
sortie port browser 3000:3000
```

Get the WebSocket URL with `sortie logs --follow=false --tail 30 browser`. Use that URL with the client's `chromium.connect()`, substituting the local tunnel port and keeping the path. Browser processes run on the worker. No positional arguments. To change the remote port, set `PLAYWRIGHT_PORT` in the env file and update the tunnel.
