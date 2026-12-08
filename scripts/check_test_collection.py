#!/usr/bin/env python3
"""Fail when a declared Go test/fuzz/benchmark/example is not collected.

`go test ./...` collects every Test/Fuzz/Benchmark/Example a file declares,
but a file behind a build tag no gate builds (or naming a suffix no gate
uses) declares tests that run nowhere: nothing in the run lists them, so
the binary passes with them absent. This guard enumerates declarations by
source parse and requires each one either to run in the collected-test
listing of a build the gate runs (host and the cross GOOS set), or to be
named in ALLOWLIST below with a reason. A helper-only _test.go file (an
empty `package x` residue, or helpers like killPID) declares none and is
not flagged here; an empty file is still dead weight other checks own.

Run: python3 scripts/check_test_collection.py  (or under make check).
"""

import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Declared but deliberately uncollected, one entry per test name. Empty:
# `internal/version` gained tests when this guard landed, so no package
# needs an exception. Add an entry only with a reason a reviewer can
# re-derive from the tree (e.g. a test that needs a platform no gate runs).
ALLOWLIST: dict[str, str] = {}

_DECL = re.compile(
    r"^func\s+(Test[A-Za-z0-9_]*|Fuzz[A-Za-z0-9_]*|Benchmark[A-Za-z0-9_]*|Example[A-Za-z0-9_]*)\s*\(",
    re.MULTILINE,
)
# A declaration on a *_test.go is collected only if its build constraints
# admit a configuration a gate builds. Parse //go:build tags crudely but
# fully: a file is in scope for a GOOS if every tag expression on it
# evaluates true for that GOOS, where unknown tags (custom build tags,
# `tools`) read false unless the gate builds them (no gate builds `tools`).
GOOSES = ("linux", "darwin", "windows")


def _tag_value(tag: str, goos: str) -> bool:
    if tag == goos:
        return True
    if tag == "unix":
        return goos != "windows"
    if tag in ("linux", "darwin", "windows"):
        return False
    # GOARCH / release / custom tags: unknown here. `!tag` handles the
    # negated custom-tag case; a bare unknown tag must not admit the file.
    return False


def _eval_expr(expr: str, goos: str) -> bool:
    tokens = re.findall(r"&&|\|\||!|\(|\)|[A-Za-z0-9_.]+", expr)
    pos = [0]

    def peek() -> str:
        return tokens[pos[0]] if pos[0] < len(tokens) else ""

    def take() -> str:
        tok = tokens[pos[0]]
        pos[0] += 1
        return tok

    def parse_or() -> bool:
        val = parse_and()
        while peek() == "||":
            take()
            rhs = parse_and()
            val = val or rhs
        return val

    def parse_and() -> bool:
        val = parse_unary()
        while peek() == "&&":
            take()
            rhs = parse_unary()
            val = val and rhs
        return val

    def parse_unary() -> bool:
        if peek() == "!":
            take()
            return not parse_unary()
        return parse_atom()

    def parse_atom() -> bool:
        if peek() == "(":
            take()
            val = parse_or()
            if peek() == ")":
                take()
            return val
        return _tag_value(take(), goos)

    return parse_or()


def _admitted(constraints: list[str], goos: str) -> bool:
    # Multiple //go:build lines are ANDed; an old-style // +build line is
    # OR of its comma-free space-separated tag groups. Support both.
    exprs: list[str] = []
    for line in constraints:
        m = re.match(r"^//go:build\s+(.+)$", line)
        if m:
            exprs.append(m.group(1).strip())
            continue
        m = re.match(r"^// \+build\s+(.+)$", line)
        if m:
            groups = m.group(1).split()
            if groups:
                exprs.append(" || ".join(f"({g.replace(',', ' && ')})" for g in groups))
    return all(_eval_expr(e, goos) for e in exprs) if exprs else True


def _constraints_and_decls(path: str) -> tuple[list[str], list[str]]:
    with open(path, encoding="utf-8", errors="replace") as fh:
        text = fh.read()
    head = text.split("\n\n", 1)[0]
    constraints = [ln.strip() for ln in head.splitlines() if ln.strip().startswith("//")]
    # Filename suffixes also gate collection: _unix_test.go / _windows_test.go
    # are the same as //go:build unix/windows, and _test.go itself is required.
    stem = os.path.basename(path)
    for suffix in ("_windows", "_linux", "_darwin", "_unix"):
        if stem.endswith(suffix + "_test.go"):
            constraints.append(f"//go:build {'windows' if suffix == '_windows' else 'unix' if suffix == '_unix' else suffix[1:]}")
    return constraints, _DECL.findall(text)


def _declared() -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    for base, dirs, files in os.walk(ROOT):
        if ".git" in dirs:
            dirs.remove(".git")
        if ".scratch" in dirs:
            dirs.remove(".scratch")
        for name in files:
            if not name.endswith("_test.go"):
                continue
            path = os.path.join(base, name)
            constraints, names = _constraints_and_decls(path)
            if not names:
                continue
            rel = os.path.relpath(path, ROOT)
            admitted = [g for g in GOOSES if _admitted(constraints, g)]
            if not admitted:
                for n in names:
                    out.setdefault(n, []).append(f"{rel} (no gated GOOS admits it)")
            else:
                for n in names:
                    out.setdefault(n, []).append(rel)
    return out


def _collected() -> set[str]:
    # `go test -list` compiles AND EXECUTES the test binary, so a
    # cross-GOOS leg (windows binary on a linux host) lists nothing but
    # still exits 0 for the package lines that do run. Compile each
    # test binary with `go test -c` for the target and read its collected
    # names with `go tool nm`: the testing mains embed the test names as
    # string symbols under the package path. That is the collected set
    # the binary would run; a name absent there runs nowhere.
    import tempfile

    collected: set[str] = set()
    pkgs = subprocess.run(
        ["go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./..."],
        capture_output=True, text=True, cwd=ROOT, timeout=300,
    )
    if pkgs.returncode != 0:
        raise SystemExit(f"check_test_collection: go list failed:\n{(pkgs.stderr or pkgs.stdout)[-4000:]}")
    pkglist = [ln.strip() for ln in pkgs.stdout.splitlines() if ln.strip()]
    env = dict(os.environ)
    env["CGO_ENABLED"] = "0"
    with tempfile.TemporaryDirectory() as td:
        for goos in GOOSES:
            e = dict(env)
            e.update(GOOS=goos, GOARCH="amd64")
            for pkg in pkglist:
                short = pkg.rsplit("/", 1)[-1]
                out = os.path.join(td, f"{goos}-{short}.test")
                r = subprocess.run(
                    ["go", "test", "-c", "-o", out, pkg],
                    capture_output=True, text=True, cwd=ROOT, env=e, timeout=600,
                )
                if r.returncode != 0:
                    if goos == "linux":
                        raise SystemExit(f"check_test_collection: go test -c failed for {goos} {pkg}:\n{(r.stderr or r.stdout)[-4000:]}")
                    continue
                nm = subprocess.run(
                    ["go", "tool", "nm", out], capture_output=True, text=True, timeout=120,
                )
                for line in nm.stdout.splitlines():
                    sym = line.rsplit(None, 1)[-1] if line.split() else ""
                    # Testing mains register names as `pkg.TestX` symbols
                    # (and `...TestX.func1` closures); keep the base name.
                    for prefix in (pkg + ".",):
                        if sym.startswith(prefix):
                            base = sym[len(prefix):].split(".")[0]
                            if base and (base.startswith(("Test", "Fuzz", "Benchmark", "Example"))):
                                collected.add(base)
    return collected


def uncollected() -> list[str]:
    declared = _declared()
    collected = _collected()
    missing: list[str] = []
    for name in sorted(declared):
        if name in collected or name in ALLOWLIST:
            continue
        where = "; ".join(declared[name])
        missing.append(f"{name} ({where})")
    return missing


def main() -> int:
    missing = uncollected()
    if missing:
        print("check_test_collection: declared tests no gated build collects:", file=sys.stderr)
        for m in missing:
            print(f"  {m}", file=sys.stderr)
        print("  (add the test to a built file, or name it in ALLOWLIST with a reason)", file=sys.stderr)
        return 1
    print("ok: every declared test is collected by a gated build")
    return 0


if __name__ == "__main__":
    sys.exit(main())
