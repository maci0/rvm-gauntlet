"""Pin that make-sbom.py emits LF bytes on every platform.

The CycloneDX SBOM ships in release assets and its bytes feed checksums;
on a Windows (or CRLF-translating) host, open(..., "w") without
newline= would translate "\n" to CRLF and change the asset. Run:
python3 scripts/make_sbom_lf_test.py  (or under pytest).
"""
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


if __name__ == "__main__":
    test_sbom_lf()
    print("ok")
