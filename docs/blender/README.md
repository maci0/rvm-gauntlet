# Distributed Blender rendering with Sortie

Each Sortie worker renders one inclusive frame range from a Blender scene. Assign disjoint ranges to render an animation in parallel. A single frame stays on one worker.

## Prepare the workers

Install Sortie on the launching machine. Each SSH worker needs the same Blender version on its login PATH, tmux, and access to the scene and its assets. Mount the shared output directory at the same absolute path on every worker and grant the SSH user write access. Use a separate directory per job so another render cannot overwrite its frames.

Verify Blender and the input scene on each host:

```sh
for host in render-a render-b; do
  ssh "$host" 'blender --version && command -v tmux && test -r /shared/shot.blend' || exit 1
done
```

## Launch a render

Pass four arguments after `--`: the absolute scene path, absolute output directory, first frame and last frame. Both frame numbers must be positive integers up to 1048574. One worker can render a single frame by using the same number twice.

```sh
sortie up --backend=ssh --host=render-a --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 1 50
sortie up --backend=ssh --host=render-b --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 51 100
```

Keep the session ID printed by each launch. The profile runs Blender in background mode with embedded Python auto-execution disabled. It uses the scene's render engine and writes the main render as a PNG sequence.

## Check results and retry frames

Run `sortie logs ID` for Blender's output and `sortie wait ID` for each worker's exit status. In the example, the shared directory should contain `frame-000001.png` through `frame-000100.png`. Check for missing or empty frames from a machine with the share mounted:

```sh
for frame in $(seq 1 100); do
  path=$(printf '/shared/renders/shot/frame-%06d.png' "$frame")
  [ -s "$path" ] || printf 'Missing or empty: %s\n' "$path"
done
```

After the original worker stops, rerun the launch for any range that needs rendering again. Once the output is verified, remove each session with `sortie rm ID`. Frames in the shared output directory remain available.
