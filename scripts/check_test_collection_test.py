"""Pin that check_test_collection qualifies test names by package.

The guard once keyed declared/collected tests by bare name, so a
collected `FuzzReleaseTag` in one package (internal/github) masked an
uncollected declaration of the same name in another (internal/cli) —
a test running nowhere passed the gate. Keys are now
`<import-path>.<Name>` with `-`/`/`/`.` normalized alike on both sides
(go tool nm replaces `-` in package paths with `.`). Run:
python3 scripts/check_test_collection_test.py  (or under pytest,
via make check's py-compile; the Makefile runs this gate directly).

These tests do not compile any test binary: they pin the keying the
guard's containment logic rests on, plus one structural check that the
guard never keys a bare name into its collected set anymore.
"""

import importlib.util
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
_spec = importlib.util.spec_from_file_location(
    "check_test_collection", os.path.join(ROOT, "scripts", "check_test_collection.py")
)
_guard = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_guard)


def test_qualified_distinguishes_same_name_in_two_packages() -> None:
    gh = _guard._qualified("github.com/maci0/rvm-gauntlet/internal/github", "FuzzReleaseTag")
    cli = _guard._qualified("github.com/maci0/rvm-gauntlet/internal/cli", "FuzzReleaseTag")
    assert gh != cli, "same bare name in two packages must not share a key"
    assert gh.endswith(".FuzzReleaseTag") and cli.endswith(".FuzzReleaseTag")


def test_qualified_matches_nm_dash_mangling() -> None:
    # `_declared` derives the import path from `go list` (real dashes);
    # `_collected` derives it from `go tool nm` symbols. nm keeps the
    # dash too (`github.com/maci0/rvm-gauntlet/internal/cli.TestX`), so
    # `_collected` must normalize the whole symbol with the same
    # non-identifier -> dot rule before prefixing; both sides then agree.
    import re

    from_list = _guard._qualified("github.com/maci0/rvm-gauntlet/internal/cli", "TestX")
    sym = "github.com/maci0/rvm-gauntlet/internal/cli.TestX"
    norm = re.sub(r"[^A-Za-z0-9_]", ".", sym)
    assert norm == from_list


def test_guard_has_no_bare_key_paths_left() -> None:
    # Structural pin: no code path may add a bare test name to the
    # collected set or key a declaration by it (the original hole).
    with open(os.path.join(ROOT, "scripts", "check_test_collection.py"), encoding="utf-8") as fh:
        src = fh.read()
    assert "collected.add(base)" not in src, "bare-name collected key regressed"
    assert "out.setdefault(n," not in src, "bare-name declared key regressed"


def test_declared_keys_are_qualified() -> None:
    declared = _guard._declared()
    assert declared, "no declarations found"
    for key in declared:
        assert "." in key, f"unqualified declared key: {key}"
    # The live cross-package collision that motivated the fix.
    hits = [
        k
        for k, where in declared.items()
        if k.endswith(".FuzzReleaseTag") and any("fuzz_releasetag" in w for w in where)
    ]
    assert hits, "internal/cli FuzzReleaseTag declaration missing from _declared()"


if __name__ == "__main__":
    test_qualified_distinguishes_same_name_in_two_packages()
    test_qualified_matches_nm_dash_mangling()
    test_guard_has_no_bare_key_paths_left()
    test_declared_keys_are_qualified()
    print("ok")
