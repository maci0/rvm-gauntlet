# Ray

Run a Python script with a local Ray runtime. The Linux worker needs util-linux `unshare` with `--keep-caps` and `setpriv`, iproute2 `ip`, Python with Ray installed, and permission to create unprivileged user, PID and network namespaces. The isolated network contains only loopback. Stage input files and dependencies on the worker before launching.

```sh
sortie run --backend=ssh --host=worker --workdir=/srv/jobs -d --name ray-job ray task.py input.json
sortie logs --follow=false --tail 30 ray-job
sortie wait ray-job
```

Pass a readable worker `.py` file first, then its arguments. Call `ray.init()` in the script to start local Ray and write results to the working directory or an explicit output path. The profile is for single-worker jobs. Its Ray listeners stay inside the job's namespace.
