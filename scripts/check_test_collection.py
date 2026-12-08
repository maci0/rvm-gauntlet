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
from concurrent.futures import ThreadPoolExecutor

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Declared but deliberately uncollected, one entry per package-qualified
# test name (`<import-path-with-dashes>.<Name>`; see `_collected`). Empty:
# `internal/version` gained tests when this guard landed, so no package
# needs an exception. Add an entry only with a reason a reviewer can
# re-derive from the tree (e.g. a test that needs a platform no gate runs).
ALLOWLIST: dict[str, str] = {}


def _qualified(pkg: str, name: str) -> str:
    # Qualified key: every non-identifier byte of the package path becomes
    # a dot, so `github.com/maci0/rvm-gauntlet/internal/cli.TestX` (go list,
    # dashes kept) and the nm symbol form agree after the same
    # normalization in `_collected`. Keying by bare name let one package's
    # collected test (FuzzReleaseTag exists in both internal/github and
    # internal/cli) mask another package's uncollected declaration.
    return re.sub(r"[^A-Za-z0-9_]", ".", pkg) + "." + name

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


def _pkg_import_paths() -> dict[str, str]:
    # Map each directory (relative to ROOT) to its import path via one
    # `go list` on the whole module; the directory is the only stable key
    # for a declared test, the import path matches the nm symbols.
    pkgs = subprocess.run(
        ["go", "list", "-f", "{{.ImportPath}}|{{.Dir}}", "./..."],
        capture_output=True, text=True, cwd=ROOT, timeout=300,
    )
    if pkgs.returncode != 0:
        raise SystemExit(f"check_test_collection: go list failed:\n{(pkgs.stderr or pkgs.stdout)[-4000:]}")
    out: dict[str, str] = {}
    root_real = os.path.realpath(ROOT)
    for line in pkgs.stdout.splitlines():
        if "|" not in line:
            continue
        pkg, d = line.split("|", 1)
        # realpath both sides: `go list` reports the symlink-resolved Dir
        # (/workspace/...) while os.walk(ROOT) walks the logical path
        # (/agent/repos/...), so a plain relpath keys every package wrong.
        out[os.path.relpath(os.path.realpath(d.strip()), root_real)] = pkg.strip()
    return out


def _needed_gooses(pkg_by_dir: dict[str, str]) -> dict[str, set[str]]:
    # Which GOOSes each package actually needs compiled: the union of
    # GOOSes admitting some declared test in that package. Compiling a
    # package for a GOOS no declared test admits can only re-collect
    # names another GOOS already collected (admission is per-file, and
    # a file admitted for GOOS X is collected in X's binary), plus
    # non-test-file symbols `_collected` filters out. Pruning those
    # legs is pure saving: same `collected` set, fewer compiles.
    # Packages with no declared tests map to empty (no compile needed).
    needed: dict[str, set[str]] = {}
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
            pkg = pkg_by_dir.get(os.path.relpath(os.path.realpath(base), os.path.realpath(ROOT)))
            if pkg is None:
                continue
            needed.setdefault(pkg, set()).update(g for g in GOOSES if _admitted(constraints, g))
    return needed


def _declared() -> dict[str, list[str]]:
    pkg_by_dir = _pkg_import_paths()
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
            pkg = pkg_by_dir.get(os.path.relpath(os.path.realpath(base), os.path.realpath(ROOT)))
            if pkg is None:
                # A test file in a directory no `go list ./...` reaches
                # (nested module, excluded dir) is collected nowhere; key
                # it by its path so no bare name can mask it.
                for n in names:
                    out.setdefault(_qualified(rel, n), []).append(f"{rel} (no package in the main module admits it)")
                continue
            admitted = [g for g in GOOSES if _admitted(constraints, g)]
            if not admitted:
                for n in names:
                    out.setdefault(_qualified(pkg, n), []).append(f"{rel} (no gated GOOS admits it)")
            else:
                for n in names:
                    out.setdefault(_qualified(pkg, n), []).append(rel)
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
    # Compile with the same build tags the gate builds with: `make check`
    # exports GOFLAGS=-mod=readonly -tags=<TAILCAT_TAGS> (Makefile), so the
    # ambient GOFLAGS must flow through. Dropping it would parse the
    # untagged tailcat superset the shipped binary omits (ts_omit_* in
    # TAILCAT_TAGS) — a different compiled set from every gated `go test`,
    # where a build-tagged file could parse one way here and build
    # another (or nowhere) in the gate.
    env = dict(os.environ)
    env["CGO_ENABLED"] = "0"
    pkgs = subprocess.run(
        ["go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./..."],
        capture_output=True, text=True, cwd=ROOT, env=env, timeout=300,
    )
    if pkgs.returncode != 0:
        raise SystemExit(f"check_test_collection: go list failed:\n{(pkgs.stderr or pkgs.stdout)[-4000:]}")
    pkglist = [ln.strip() for ln in pkgs.stdout.splitlines() if ln.strip()]
    needed = _needed_gooses(_pkg_import_paths())
    # Only compile (pkg, GOOS) pairs some declared test admits: other
    # pairs re-collect the same names. Parallel across pairs (each is
    # an independent `go test -c` + `go tool nm`; the Go build cache
    # is safe for concurrency) — serially this was the gate's longest
    # step (~37s for 36 compiles). On failure of a linux leg, bail
    # (host build must work); on other legs, print the skip and count
    # it so a silently-missing collected set never reads as success.
    jobs = [(pkg, goos) for pkg in pkglist for goos in sorted(needed.get(pkg, set()))]
    skipped: list[str] = []

    def _collect_one(job: tuple[str, str]) -> set[str]:
        pkg, goos = job
        e = dict(env)
        e.update(GOOS=goos, GOARCH="amd64")
        with tempfile.TemporaryDirectory() as td:
            out = os.path.join(td, "x.test")
            r = subprocess.run(
                ["go", "test", "-c", "-o", out, pkg],
                capture_output=True, text=True, cwd=ROOT, env=e, timeout=600,
            )
            if r.returncode != 0:
                if goos == "linux":
                    raise SystemExit(f"check_test_collection: go test -c failed for {goos} {pkg}:\n{(r.stderr or r.stdout)[-4000:]}")
                skipped.append(f"{goos} {pkg}: {(r.stderr or r.stdout)[-500:]}")
                return set()
            nm = subprocess.run(
                ["go", "tool", "nm", out], capture_output=True, text=True, timeout=120,
            )
            found: set[str] = set()
            for line in nm.stdout.splitlines():
                sym = line.rsplit(None, 1)[-1] if line.split() else ""
                # Testing mains register names as `pkg.TestX` symbols
                # (and `...TestX.func1` closures); keep the base name
                # under this package's qualified key, never bare: the
                # same name in another package must not mask it.
                # Normalize the whole symbol the same way `_declared`
                # normalizes the import path: nm keeps `-` in package
                # paths (`rvm-gauntlet/internal/cli.TestX`), but a
                # prefix built from the qualified key never matches it
                # raw, and `_qualified(pkg, "")` adds a trailing dot
                # that shifts the name by one segment.
                norm = re.sub(r"[^A-Za-z0-9_]", ".", sym)
                prefix = re.sub(r"[^A-Za-z0-9_]", ".", pkg) + "."
                if norm.startswith(prefix):
                    base = norm[len(prefix):].split(".")[0]
                    if base and (base.startswith(("Test", "Fuzz", "Benchmark", "Example"))):
                        found.add(_qualified(pkg, base))
            return found

    collected: set[str] = set()
    workers = min(4, len(jobs)) if jobs else 1
    with ThreadPoolExecutor(max_workers=workers) as ex:
        for found in ex.map(_collect_one, jobs):
            collected.update(found)
    if skipped:
        print(f"check_test_collection: skipped {len(skipped)} cross compile(s); declared tests only in those legs will be reported uncollected:", file=sys.stderr)
        for s in skipped:
            print(f"  {s}", file=sys.stderr)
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
