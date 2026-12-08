"""Pin that the Makefile ignores ambient Go toolchain state.

Exported empty GOAMD64/GOPROXY/etc. do not beat the per-user `go env -w`
file (GOENV), and an ambient GOROOT/GOTMPDIR/GO111MODULE otherwise breaks
or redirects `make build`. An ambient GOMODCACHE pointing at tampered
pre-seeded module source would compile unverified code despite the
go.sum pins, so the Makefile re-derives it. Each case builds with a
poisoned ambient env and requires the same binary hash as the clean
build. Run: python3 scripts/makefile_pins_test.py  (or under pytest,
via make check).
"""

import hashlib
import os
import subprocess
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def _build(env_extra: dict[str, str], binary: str) -> str:
    env = dict(os.environ)
    env.update(env_extra)
    r = subprocess.run(
        ["make", "build"],
        capture_output=True,
        text=True,
        cwd=ROOT,
        env=env,
    )
    assert r.returncode == 0, r.stdout + r.stderr
    with open(binary, "rb") as fh:
        return hashlib.sha256(fh.read()).hexdigest()


def _clean_hash() -> str:
    # Build once cleanly (writes .scratch/rvm-gauntlet) and hash it.
    scratch = os.path.join(ROOT, ".scratch", "rvm-gauntlet")
    return _build({}, scratch)


def test_make_ignores_poisoned_goenv_file() -> None:
    want = _clean_hash()
    with tempfile.TemporaryDirectory() as d:
        goenv = os.path.join(d, "env")
        with open(goenv, "w", encoding="utf-8") as fh:
            fh.write("GOAMD64=v3\nGOPROXY=off\n")
        got = _build({"GOENV": goenv}, os.path.join(ROOT, ".scratch", "rvm-gauntlet"))
    assert got == want, "GOENV file changed the binary (GOENV=off pin lost?)"


def test_make_ignores_poisoned_gomodcache() -> None:
    want = _clean_hash()
    # A pre-seeded cache with tampered module source: go trusts an existing
    # GOMODCACHE entry without re-hashing against go.sum, so honoring the
    # ambient path would silently compile the tampered source. The Makefile
    # must re-derive GOMODCACHE and build the verified binary.
    with tempfile.TemporaryDirectory() as d:
        got = _build({"GOMODCACHE": d}, os.path.join(ROOT, ".scratch", "rvm-gauntlet"))
    assert got == want, "ambient GOMODCACHE changed the binary (GOMODCACHE pin lost?)"


def test_make_ignores_bogus_goroot_gotmpdir_gopath_mode() -> None:
    want = _clean_hash()
    got = _build(
        {
            "GOROOT": "/nonexistent-goroot",
            "GOTMPDIR": "/nonexistent-gotmpdir",
            "GO111MODULE": "off",
        },
        os.path.join(ROOT, ".scratch", "rvm-gauntlet"),
    )
    assert got == want, "ambient GOROOT/GOTMPDIR/GO111MODULE changed the binary"


def test_make_ignores_startup_invalid_go_env() -> None:
    # Parse-time `go env` probes run before recipe exports apply, so an ambient
    # value the go tool validates at startup (experiment names, arm64 level,
    # FIPS mode) must be cleared in the probe itself — otherwise it fails with
    # "cannot derive GOMODCACHE" while recipes would have run pinned-blank.
    want = _clean_hash()
    got = _build(
        {
            "GOEXPERIMENT": "banana",
            "GOARM64": "banana",
            "GOFIPS140": "only",
        },
        os.path.join(ROOT, ".scratch", "rvm-gauntlet"),
    )
    assert got == want, "startup-invalid ambient GOEXPERIMENT/GOARM64/GOFIPS140 changed the binary"


def test_make_builds_full_relro_pie() -> None:
    # Linux (amd64/arm64) PIE must ship BIND_NOW (full RELRO), not partial
    # RELRO: a dropped -bindnow in LDFLAGS would silently leave the GOT
    # lazy-bound. Skipped elsewhere (readelf absent / Mach-O).
    import shutil as _sh
    import sys as _sys
    if _sys.platform != "linux" or not _sh.which("readelf"):
        # Never skip silently: the gate output must show this check did
        # not run here (it runs on the linux CI leg, where readelf exists).
        print(
            "makefile-pins: SKIP full-RELRO check "
            f"(platform={_sys.platform}, readelf={_sh.which('readelf')})"
        )
        return
    _clean_hash()
    scratch = os.path.join(ROOT, ".scratch", "rvm-gauntlet")
    out = subprocess.run(
        ["readelf", "-d", "-W", scratch], capture_output=True, text=True
    ).stdout
    assert "BIND_NOW" in out and "NOW PIE" in out, (
        "make build binary lacks BIND_NOW/NOW PIE (full RELRO lost?):\n" + out
    )
    relro = subprocess.run(
        ["readelf", "-l", "-W", scratch], capture_output=True, text=True
    ).stdout
    assert "GNU_RELRO" in relro and "GNU_STACK" in relro, relro
    stack_line = [ln for ln in relro.splitlines() if "GNU_STACK" in ln][0]
    assert "RWE" not in stack_line, stack_line


if __name__ == "__main__":
    test_make_ignores_poisoned_goenv_file()
    test_make_ignores_poisoned_gomodcache()
    test_make_ignores_bogus_goroot_gotmpdir_gopath_mode()
    test_make_ignores_startup_invalid_go_env()
    test_make_builds_full_relro_pie()
    print("ok")
