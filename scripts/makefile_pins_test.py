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


if __name__ == "__main__":
    test_make_ignores_poisoned_goenv_file()
    test_make_ignores_poisoned_gomodcache()
    test_make_ignores_bogus_goroot_gotmpdir_gopath_mode()
    print("ok")
