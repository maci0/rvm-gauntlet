# Redis

The worker runs the installed `redis-server` in the foreground on IPv4 loopback with protected mode enabled. Use a trusted worker and client machine because loopback peers can access Redis without a password.

```sh
sortie run --backend=ssh --host=worker -d --name cache redis
sortie port cache 6379:6379
```

In another terminal, run `redis-cli -h 127.0.0.1 -p 6379 ping`. No positional arguments. To change the remote port, set `REDIS_PORT` in the env file and update the tunnel.

Redis uses its default snapshot policy and stores data in `redis-data` under the profile working directory. Keep the default directory for session isolation. Export data you need before removing the session.
