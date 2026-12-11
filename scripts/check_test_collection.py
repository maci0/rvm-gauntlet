#!/usr/bin/env python3
"""Fail when a declared Go test/fuzz/benchmark/example is not collected.

A file behind a build tag or filename suffix no gate builds declares tests
that run nowhere, and the run passes with them absent. This guard parses
declarations from source and requires each to be collected by a gated
build (host and the cross GOOS set) or named in ALLOWLIST with a reason.
A helper-only _test.go file declares none and is not flagged here.

Run: python3 scripts/check_test_collection.py  (or under make check).
"""

import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Declared but deliberately uncollected, keyed by `_qualified` name. Add an
# entry only with a reason a reviewer can re-derive from the tree (e.g. a
# test that needs a platform no gate runs).
ALLOWLIST: dict[str, str] = {}


# Every non-identifier byte of a package path or symbol becomes a dot.
_NON_IDENT = re.compile(r"[^A-Za-z0-9_]")


def _qualified(pkg: str, name: str) -> str:
    # Every non-identifier byte of the package path becomes a dot, so the
    # go list form and the nm symbol form agree after the same
    # normalization in `_collected`. Never key by bare name: one package's
    # collected test (FuzzReleaseTag is in internal/github and internal/cli)
    # would mask another's uncollected declaration.
    return _NON_IDENT.sub(".", pkg) + "." + name

_DECL = re.compile(
    r"^func\s+(Test[A-Za-z0-9_]*|Fuzz[A-Za-z0-9_]*|Benchmark[A-Za-z0-9_]*|Example[A-Za-z0-9_]*)\s*\(",
    re.MULTILINE,
)
# A *_test.go file is in scope for a GOOS if every build constraint on it
# evaluates true for that GOOS; unknown tags (custom, `tools`) read false,
# since no gate builds them.
GOOSES = ("linux", "darwin", "windows")


def _tag_value(tag: str, goos: str) -> bool:
    if tag == goos:
        return True
    if tag == "unix":
        return goos != "windows"
    if tag in ("linux", "darwin", "windows"):
        return False
    # GOARCH / release / custom tags: a bare unknown tag must not admit the
    # file (`!tag` then admits it).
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
    # Multiple //go:build lines are ANDed; an old-style // +build line ORs
    # its space-separated groups, each ANDing its comma-separated tags.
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
    # Filename suffixes gate too: _<goos>_test.go equals //go:build <goos>.
    stem = os.path.basename(path)
    for suffix in ("_windows", "_linux", "_darwin", "_unix"):
        if stem.endswith(suffix + "_test.go"):
            constraints.append(f"//go:build {'windows' if suffix == '_windows' else 'unix' if suffix == '_unix' else suffix[1:]}")
    return constraints, _DECL.findall(text)


# _pkg_by_dir and _decls memoize the two pure inputs of the guard: one run
# reads the tree once and runs `go list` once, where _declared and
# _collected would each re-walk every _test.go file and re-list the module.
_pkg_by_dir: dict[str, str] | None = None
_decls: list[tuple[str, str | None, list[str], list[str]]] | None = None


def _pkg_import_paths() -> dict[str, str]:
    global _pkg_by_dir
    if _pkg_by_dir is not None:
        return _pkg_by_dir
    # Map each directory (relative to ROOT), the only stable key for a
    # declared test, to its import path, which matches the nm symbols.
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
        # while os.walk(ROOT) walks the logical path.
        out[os.path.relpath(os.path.realpath(d.strip()), root_real)] = pkg.strip()
    _pkg_by_dir = out
    return out


def _test_decls() -> list[tuple[str, str | None, list[str], list[str]]]:
    # Every _test.go file that declares tests: (path relative to ROOT, import
    # path or None when no main-module package admits the directory, build
    # constraints, declared names). .git and .scratch are not walked.
    global _decls
    if _decls is not None:
        return _decls
    root_real = os.path.realpath(ROOT)
    pkg_by_dir = _pkg_import_paths()
    _decls = []
    for base, dirs, files in os.walk(ROOT):
        dirs[:] = [d for d in dirs if d not in (".git", ".scratch")]
        for name in files:
            if not name.endswith("_test.go"):
                continue
            path = os.path.join(base, name)
            constraints, names = _constraints_and_decls(path)
            if not names:
                continue
            pkg = pkg_by_dir.get(os.path.relpath(os.path.realpath(base), root_real))
            _decls.append((os.path.relpath(path, ROOT), pkg, constraints, names))
    return _decls


def _needed_gooses() -> dict[str, set[str]]:
    # Per package, the GOOSes admitting some declared test in it. Any other
    # GOOS would only re-collect names already collected (a file admitted
    # for GOOS X is collected in X's binary), so pruning it keeps the same
    # `collected` set with fewer compiles. Packages without declared tests
    # are absent (no compile).
    needed: dict[str, set[str]] = {}
    for _rel, pkg, constraints, _names in _test_decls():
        if pkg is not None:
            needed.setdefault(pkg, set()).update(g for g in GOOSES if _admitted(constraints, g))
    return needed


def _declared() -> dict[str, list[str]]:
    out: dict[str, list[str]] = {}
    for rel, pkg, constraints, names in _test_decls():
        if pkg is None:
            # A directory `go list ./...` misses (nested module,
            # excluded dir) is collected nowhere; key by path.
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
    # `go test -list` executes the binary, so a cross-GOOS leg lists
    # nothing yet exits 0. Instead compile with `go test -c` for the target
    # and read the test names the testing main embeds as symbols under the
    # package path (`go tool nm`): a name absent there runs nowhere.
    import tempfile

    collected: set[str] = set()
    # Keep the ambient GOFLAGS: `make check` exports
    # GOFLAGS=-mod=readonly -tags=<TAILCAT_TAGS> (Makefile), and without
    # the ts_omit_* tags this would compile a different set than every
    # gated `go test`.
    env = dict(os.environ)
    env["CGO_ENABLED"] = "0"
    pkgs = subprocess.run(
        ["go", "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./..."],
        capture_output=True, text=True, cwd=ROOT, env=env, timeout=300,
    )
    if pkgs.returncode != 0:
        raise SystemExit(f"check_test_collection: go list failed:\n{(pkgs.stderr or pkgs.stdout)[-4000:]}")
    pkglist = [ln.strip() for ln in pkgs.stdout.splitlines() if ln.strip()]
    needed = _needed_gooses()
    # Compile only (pkg, GOOS) pairs some declared test admits, in
    # parallel (the Go build cache is concurrency-safe; serially ~37s for
    # 36 compiles). A failed linux leg aborts (the host build must work);
    # other failed legs are printed as skips, never read as success.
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
            # The package prefix is the same for every symbol of a run that
            # can span 100k nm lines, so normalize it once.
            prefix = _NON_IDENT.sub(".", pkg) + "."
            for line in nm.stdout.splitlines():
                fields = line.rsplit(None, 1)
                sym = fields[-1] if fields else ""
                # Symbols are `pkg.TestX` (and `...TestX.func1`
                # closures); keep the base name under this package's
                # qualified key, never bare. Normalize the whole symbol
                # like `_qualified`, since nm keeps `-` in package paths.
                norm = _NON_IDENT.sub(".", sym)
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
