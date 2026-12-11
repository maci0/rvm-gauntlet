#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 4 ]]; then
  echo 'usage: blender profile -- SCENE.blend OUTPUT_DIR FIRST_FRAME LAST_FRAME' >&2
  exit 2
fi
scene=$1
output=$2
first=$3
last=$4
if [[ $scene != /* || ! -f $scene || ! -r $scene || $output != /* ]]; then
  echo 'blender profile: supply a readable scene and an absolute output directory on the worker' >&2
  exit 2
fi
if [[ ! $first =~ ^[1-9][0-9]{0,6}$ || ! $last =~ ^[1-9][0-9]{0,6}$ ]] ||
   ((first > last || last > 1048574)); then
  echo 'blender profile: frames must satisfy 1 <= FIRST_FRAME <= LAST_FRAME <= 1048574' >&2
  exit 2
fi
mkdir -p -- "$output"
exec blender --background --disable-autoexec "$scene" -o "$output/frame-######" -F PNG -x 1 -f "$first..$last"
