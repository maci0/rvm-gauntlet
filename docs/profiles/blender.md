# Distributed Blender rendering with Sortie

Split an animation across workers by assigning each a disjoint frame range. One worker renders each frame using the scene’s render engine. Sortie starts Blender in background mode with embedded Python auto-execution disabled.

For a first run, follow the [eight-frame example](#end-to-end-example-render-eight-frames). It uses two SSH workers and requires no shared filesystem.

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
    classDef localTool fill:#eff6ff,stroke:#4f78b4,color:#162b4a
    classDef service fill:#fff4dc,stroke:#ac7626,color:#412d10
    classDef machine fill:#e6f5ec,stroke:#448263,color:#15392a
    class host localTool
    class scene,out service
    class a,b machine
```

Blender writes the main render as numbered PNGs. Sortie carries commands and logs over SSH. You supply the storage and file transfers.

| Output location | How to collect the sequence |
| --- | --- |
| Directory exported by the launcher | Both workers write directly to the launcher's disk. |
| Share mounted on the launcher and workers | Read completed frames from the launcher's mount. |
| Share mounted only on workers | After both sessions finish, copy the complete sequence from either worker. |
| Worker-local disks | Copy each worker's frames before releasing it. Identical paths can point to different disks. |

To copy from a worker-mounted share:

```sh
mkdir -p ./renders/shot
rsync -a render-a:/shared/renders/shot/ ./renders/shot/
```

## Render an existing scene on shared storage

Install Sortie on the launcher. Each worker needs tmux and the same Blender version on its login PATH. Mount the scene, its external assets and the output share at the same absolute paths on both workers. Give the SSH user write access to a separate output directory per job to avoid overwriting earlier frames.

```sh
for host in render-a render-b; do
  ssh "$host" 'blender --version && command -v tmux && test -r /shared/shot.blend' || exit 1
done

sortie up --backend=ssh --host=render-a --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 1 50
sortie up --backend=ssh --host=render-b --profile=blender --detach -- /shared/shot.blend /shared/renders/shot 51 100
```

The four arguments after `--` are the absolute scene path, absolute output directory, first frame and last frame. Frame numbers are inclusive integers from 1 to 1048574. Set both numbers to the same frame to render it alone.

Save the two printed session IDs. Use `sortie logs ID` for Blender output and `sortie wait ID` for each worker’s exit status. From a machine with the share mounted, check for missing or empty frames:

```sh
for frame in $(seq 1 100); do
  path=$(printf '/shared/renders/shot/frame-%06d.png' "$frame")
  [ -s "$path" ] || printf 'Missing or empty: %s\n' "$path"
done
```

After the original worker stops, rerun any missing range. Once you verify the output, use `sortie rm ID` for each session. Frames on the share survive session cleanup.

## End-to-end example: render eight frames

Run all three blocks in one Bash shell. Replace `render-a` and `render-b` with two distinct SSH hosts configured for key authentication with verified host keys.

| Machine | Requirements |
| --- | --- |
| Launcher | Sortie, Blender, Bash, jq, SSH, rsync, writable `/tmp` |
| Each worker | Matching Blender version, tmux, rsync, writable `/tmp` |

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

The launcher saves each session ID, waits for both frame ranges, then checks the eight local PNGs.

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
