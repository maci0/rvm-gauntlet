# Distributed Blender rendering with Sortie

Each Sortie worker renders one inclusive frame range from a Blender scene. Assign disjoint ranges to render an animation in parallel. A single frame stays on one worker.

## Where the frames go

```mermaid
flowchart LR
    host["Launching host · Sortie CLI"]
    a["render-a · tmux + Blender · frames 1–50"]
    b["render-b · tmux + Blender · frames 51–100"]
    scene["Shared storage · shot.blend and assets"]
    out["Shared storage · renders/shot/"]
    host -->|SSH: launch, logs, wait| a
    host -->|SSH: launch, logs, wait| b
    scene -->|read scene and assets| a
    scene -->|read scene and assets| b
    a -->|write PNGs 1–50| out
    b -->|write PNGs 51–100| out
    out -->|read via shared mount| host
```

Sortie starts and monitors Blender over SSH. Each Blender process writes its PNGs directly into the mounted output directory. With the same share mounted on the launching host, completed frames are visible there as files. If the launcher itself exports the directory, those files are already on its disk.

Without a launcher-side mount, wait for both sessions and copy the output from either worker. Both workers see the entire sequence through the shared mount:

```sh
mkdir -p ./renders/shot
rsync -a render-a:/shared/renders/shot/ ./renders/shot/
```

If each worker uses local storage, matching directory names still refer to separate disks. In that setup, copy each worker's range from its own host before releasing it. Sortie does not mount storage or automatically transfer frames.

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

## End-to-end example: render eight frames

Run the following blocks in one Bash shell on the launcher. Replace the two SSH hostnames with your own. This example uses worker-local disks and explicitly transfers the scene and frames. The launcher needs Blender, Sortie, jq, SSH and rsync. Both workers need Blender, tmux, rsync and writable `/tmp` directories. Configure SSH key authentication and verify both host keys first.

### Create and stage the scene

```bash
set -euo pipefail
hosts=(render-a render-b)
job=$(mktemp -d /tmp/sortie-blender.XXXXXXXX)
mkdir "$job/frames"
printf 'Local job directory: %s\n' "$job"

blender --background --factory-startup --python-exit-code 1 --python-expr "
import bpy
from math import radians
scene = bpy.context.scene
scene.render.engine = 'CYCLES'
scene.cycles.samples = 4
scene.render.resolution_x = 320
scene.render.resolution_y = 180
scene.render.resolution_percentage = 100
cube = bpy.data.objects['Cube']
cube.keyframe_insert(data_path='rotation_euler', frame=1)
cube.rotation_euler.z = radians(90)
cube.keyframe_insert(data_path='rotation_euler', frame=8)
bpy.ops.wm.save_as_mainfile(filepath='$job/cube.blend')
"

for host in "${hosts[@]}"; do
  ssh "$host" "mkdir -m 700 '$job' && mkdir '$job/frames'"
  rsync -a "$job/cube.blend" "$host:$job/"
done
```

### Render and collect the frames

Each detached launch prints its session ID as JSON. Both workers can render while the launcher waits.

```bash
ids=()
for i in 0 1; do
  first=$((4 * i + 1))
  last=$((first + 3))
  id=$(sortie -o json up --backend=ssh --host="${hosts[i]}" \
    --profile=blender --detach -- "$job/cube.blend" "$job/frames" "$first" "$last" |
    jq -er '.id')
  ids+=("$id")
  printf '%s: frames %s–%s, session %s\n' "${hosts[i]}" "$first" "$last" "$id"
done

for i in 0 1; do
  sortie wait "${ids[i]}"
  rsync -a "${hosts[i]}:$job/frames/" "$job/frames/"
done

for frame in {1..8}; do
  printf -v path '%s/frames/frame-%06d.png' "$job" "$frame"
  [[ -s "$path" ]] || { printf 'Missing or empty: %s\n' "$path" >&2; exit 1; }
done
printf 'Eight rendered frames are in %s/frames\n' "$job"
```

If a job fails, inspect `sortie logs ID`. After verifying the local files, remove the sessions and the staging directories created above. The local scene and frames stay in `$job`.

```bash
for i in 0 1; do
  sortie rm "${ids[i]}"
  ssh "${hosts[i]}" "rm -r -- '$job'"
done
```
