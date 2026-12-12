#!/usr/bin/env python3
"""Run service profiles against cached images on the local Docker daemon."""

import argparse
import os
from pathlib import Path
import signal
import subprocess
import sys
import uuid


IMAGES = {
    "code-server": "codercom/code-server:latest",
    "jupyter": "quay.io/jupyter/base-notebook:latest",
    "ollama": "ollama/ollama:latest",
    "playwright": None,
    "postgres": "postgres:18",
    "ray": "rayproject/ray:latest",
    "redis": "redis:7",
    "vllm": None,
}
HERE = Path(__file__).resolve().parent
DOCKER = ["docker", "--host", "unix:///var/run/docker.sock"]


def docker(*args: str, timeout: int = 15) -> subprocess.CompletedProcess[str]:
    env = {key: value for key, value in os.environ.items() if not key.startswith("DOCKER_")}
    return subprocess.run(
        [*DOCKER, *args], env=env, text=True, capture_output=True, timeout=timeout
    )


def run_profile(profile: str, image_id: str, model: str, timeout: int) -> bool:
    name = f"sortie-service-{uuid.uuid4().hex}"
    script = HERE.parent.parent / "internal" / "remote" / f"profile_{profile}.sh"
    args = []
    if profile == "postgres":
        args += ["--user", "postgres"]
    if profile == "vllm":
        args += ["--env", f"VLLM_MODEL={model}", "--env", "HF_HUB_OFFLINE=1"]

    try:
        result = docker(
            "run", "--rm", "--pull=never", "--name", name, "--init",
            "--network", "none", "--security-opt", "no-new-privileges",
            "--tmpfs", "/scratch:rw,exec,nosuid,nodev,mode=1777",
            "--mount", f"type=bind,src={script},dst=/profile.sh,readonly",
            "--mount", f"type=bind,src={HERE / 'services.sh'},dst=/services.sh,readonly",
            "--entrypoint", "/bin/bash", *args, image_id, "/services.sh", profile,
            str(timeout), timeout=timeout + 10,
        )
        if result.returncode:
            print(result.stdout + result.stderr, file=sys.stderr, end="")
            return False
        return True
    except subprocess.TimeoutExpired as error:
        print(f"{profile}: Docker exceeded the {timeout}s test budget and cleanup grace for {name}", file=sys.stderr)
        for output in (error.stdout, error.stderr):
            if output:
                print(output.decode(errors="replace"), file=sys.stderr, end="")
        return False
    finally:
        cleanup = docker("rm", "--force", "--volumes", name)
        if cleanup.returncode and "No such container:" not in cleanup.stderr:
            raise RuntimeError(f"cleanup of {name} failed: {cleanup.stderr.strip()}")


def interrupt(signum: int, _frame: object) -> None:
    raise KeyboardInterrupt(signal.Signals(signum).name)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("profiles", nargs="*", metavar="PROFILE", help=", ".join(IMAGES))
    parser.add_argument("--image", action="append", default=[], metavar="PROFILE=IMAGE")
    parser.add_argument("--model", help="absolute path to a vLLM model inside its cached image")
    parser.add_argument("--timeout", type=int, default=90, help="seconds per container (default 90)")
    args = parser.parse_args()
    if args.timeout < 1:
        parser.error("--timeout must be positive")
    if args.model and not Path(args.model).is_absolute():
        parser.error("--model must be an absolute path")

    images = IMAGES.copy()
    for override in args.image:
        profile, _, image = override.partition("=")
        if profile not in images or not image or image.startswith("-"):
            parser.error(f"invalid image override: {override}")
        images[profile] = image
    for profile in args.profiles:
        if profile not in images:
            parser.error(f"unknown profile: {profile}")

    signal.signal(signal.SIGTERM, interrupt)
    try:
        daemon = docker("version", "--format", "{{.Server.Version}}")
        if daemon.returncode:
            raise RuntimeError(daemon.stderr.strip())
        passed = failed = skipped = 0
        for profile in dict.fromkeys(args.profiles or images):
            image = images[profile]
            if not image or (profile == "vllm" and not args.model):
                print(f"SKIP {profile}: supply --image {profile}=IMAGE"
                      + (" and --model PATH" if profile == "vllm" else ""), flush=True)
                skipped += 1
                continue
            inspect = docker("image", "inspect", "--format", "{{.Id}}", image)
            if inspect.returncode:
                if "No such image:" not in inspect.stderr and "No such object:" not in inspect.stderr:
                    raise RuntimeError(inspect.stderr.strip())
                print(f"SKIP {profile}: {image} is absent locally", flush=True)
                skipped += 1
                continue
            print(f"RUN  {profile} ({image})", flush=True)
            if run_profile(profile, inspect.stdout.strip(), args.model or "", args.timeout):
                print(f"PASS {profile}", flush=True)
                passed += 1
            else:
                print(f"FAIL {profile}", flush=True)
                failed += 1
        print(f"{passed} passed, {failed} failed, {skipped} skipped")
        return 1 if failed else 2 if not passed or (args.profiles and skipped) else 0
    except (OSError, RuntimeError, subprocess.TimeoutExpired) as error:
        print(f"services: {error}", file=sys.stderr)
        return 1
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    sys.exit(main())
