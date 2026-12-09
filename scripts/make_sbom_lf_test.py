"""Pin that make-sbom.py emits LF bytes on every platform.

The SBOM is a release asset covered by checksums; on a CRLF-translating
host, open(..., "w") without newline= would change its bytes. Also pin
that ambient GOFLAGS cannot widen/narrow the compiled inventory: it must
not pull in tailscale.com/client/web (and its web-client-prebuilt
assets), which the shipped ts_omit_* build omits, and that a missing
go.sum fails. Run: python3 scripts/make_sbom_lf_test.py (or under pytest).
"""
import json
import subprocess
import sys
import tempfile
import os


def test_sbom_lf() -> None:
    with tempfile.TemporaryDirectory() as d:
        out = os.path.join(d, "sbom.json")
        r = subprocess.run(
            [sys.executable, os.path.join(os.path.dirname(__file__), "make-sbom.py"), out, "9.9.9"],
            capture_output=True, text=True, cwd=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
        )
        assert r.returncode == 0, r.stderr
        with open(out, "rb") as fh:
            data = fh.read()
        assert b"\r\n" not in data, "SBOM contains CRLF; open(newline='\\n') required"


def test_sbom_ignores_ambient_goflags() -> None:
    # -mod=mod becomes -mod=readonly and a stray GOWORK is ignored; -tags=
    # is carried verbatim. With ts_omit_webclient, web-client-prebuilt (JS
    # assets compiled only untagged) stays absent and tailcat present.
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    with tempfile.TemporaryDirectory() as d:
        out = os.path.join(d, "sbom.json")
        env = dict(
            os.environ,
            GOFLAGS="-mod=mod -tags=ts_omit_webclient",
            GOWORK="/nonexistent-go.work",
        )
        r = subprocess.run(
            [sys.executable, os.path.join(os.path.dirname(__file__), "make-sbom.py"), out, "9.9.9"],
            capture_output=True, text=True, cwd=root, env=env,
        )
        assert r.returncode == 0, r.stderr
        with open(out, encoding="utf-8") as fh:
            names = [c["name"] for c in json.load(fh)["components"]]
        assert "github.com/tailscale/web-client-prebuilt" not in names, names
        assert "github.com/tailscale/tailcat" in names, names


def test_sbom_missing_go_sum_fails() -> None:
    # A missing go.sum must fail, not emit a hashless SBOM.
    with tempfile.TemporaryDirectory() as d:
        out = os.path.join(d, "sbom.json")
        r = subprocess.run(
            [sys.executable, os.path.join(os.path.dirname(__file__), "make-sbom.py"), out, "9.9.9"],
            capture_output=True, text=True, cwd=d,
        )
        assert r.returncode != 0, "make-sbom.py succeeded with no go.sum in cwd"
        assert not os.path.exists(out), "make-sbom.py wrote an SBOM despite missing go.sum"


if __name__ == "__main__":
    test_sbom_lf()
    test_sbom_ignores_ambient_goflags()
    test_sbom_missing_go_sum_fails()
    print("ok")
