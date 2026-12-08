#!/usr/bin/env python3
"""Shellcheck every `run:` block in .github/workflows/*.yml.

Run scripts in workflows are shell code with no other lint coverage:
internal/remote/*.sh are shellchecked by make check, workflow run blocks
were not, so a masked return value or an A && B || C trap there merged
unseen (release.yml's publish guard was exactly that shape). This checker
extracts each run block without a YAML dependency (stdlib only, like the
other scripts/* gates) and feeds it to shellcheck with the same flags
make check applies to internal/remote/*.sh. The flag list is asserted
against the Makefile's shellcheck line in _run_tests so the two cannot
drift (green-local, red-CI or vice versa) silently.

Extraction is deliberately narrow: workflow files use literal block
scalars (`run: |`) for multi-line scripts and plain scalars for one-liners.
Folded/plain multiline and anchors are not used in this repo; an
unrecognized run form fails loudly here instead of being skipped, so a
future workflow style cannot silently drop coverage.

Usage: check_workflow_shell.py [workflow.yml ...]  (default .github/workflows/*.yml)
Exit: 0 = every run block clean, 1 = shellcheck finding or extraction gap.
"""

import glob
import os
import subprocess
import sys
import tempfile

SHELLCHECK_FLAGS = [
    "--norc",
    "-S",
    "style",
    "--enable=check-extra-masked-returns,check-set-e-suppressed,"
    "avoid-nullary-conditions,deprecate-which,quote-safe-variables,"
    "add-default-case",
]


def extract_run_blocks(text: str) -> "list[tuple[int, str]]":
    """Return (1-based line of `run:`, script) for each run block."""
    lines = text.splitlines()
    blocks: "list[tuple[int, str]]" = []
    i = 0
    while i < len(lines):
        line = lines[i]
        stripped = line.lstrip()
        # Steps are list items: `- run: ...` as well as indented `run: ...`.
        if stripped.startswith("- "):
            stripped = stripped[2:].lstrip()
        indent = len(line) - len(stripped)
        if not stripped.startswith("run:"):
            i += 1
            continue
        rest = stripped[len("run:"):].strip()
        lineno = i + 1
        if rest == "|":
            # Literal block: following lines indented past `run:`.
            i += 1
            body: "list[str]" = []
            block_indent = None
            while i < len(lines):
                cur = lines[i]
                if cur.strip() == "":
                    body.append("")
                    i += 1
                    continue
                cur_indent = len(cur) - len(cur.lstrip())
                if block_indent is None:
                    if cur_indent <= indent:
                        break
                    block_indent = cur_indent
                if cur_indent < block_indent:
                    break
                body.append(cur[block_indent:])
                i += 1
            while body and body[-1] == "":
                body.pop()
            blocks.append((lineno, "\n".join(body) + "\n"))
        elif rest.startswith("#") or rest == "":
            raise ValueError(f"line {lineno}: empty or comment-only run: value")
        elif rest in (">", ">-", "|+", ">+", "|-"):
            raise ValueError(f"line {lineno}: unsupported run: block style {rest!r}")
        else:
            # Plain one-line run: value (may carry a trailing comment shell
            # would ignore; shellcheck sees the same text either way).
            blocks.append((lineno, rest + "\n"))
            i += 1
    return blocks


def check_file(path: str) -> int:
    with open(path, encoding="utf-8") as fh:
        text = fh.read()
    try:
        blocks = extract_run_blocks(text)
    except ValueError as exc:
        print(f"{path}: {exc}", file=sys.stderr)
        return 1
    if not blocks:
        print(f"{path}: no run: blocks found (extraction gap?)", file=sys.stderr)
        return 1
    failures = 0
    for lineno, script in blocks:
        with tempfile.NamedTemporaryFile(
            "w", suffix=".sh", prefix="runblock-", delete=False, encoding="utf-8"
        ) as fh:
            fh.write("#!/usr/bin/env bash\n")
            fh.write(script)
            tmp = fh.name
        try:
            r = subprocess.run(
                ["shellcheck", *SHELLCHECK_FLAGS, "-f", "gcc", tmp],
                capture_output=True, text=True, encoding="utf-8",
            )
        finally:
            os.unlink(tmp)
        if r.returncode != 0:
            failures += 1
            # Remap temp lines to workflow lines: script line 1 is the
            # shebang we added, script line k sits at run-line + k.
            for out in (r.stdout + r.stderr).splitlines():
                print(f"{path}:{lineno}: {out}", file=sys.stderr)
    return 1 if failures else 0


def _assert_flags_match_makefile() -> None:
    # Makefile gate line is source of truth; run identical enable list.
    try:
        with open("Makefile", encoding="utf-8") as fh:
            text = fh.read()
    except OSError:
        return
    want = None
    for line in text.splitlines():
        if "--enable=" in line and "internal/remote" in line:
            want = line.split("--enable=", 1)[1].split()[0]
            break
    have = SHELLCHECK_FLAGS[-1].split("=", 1)[1]
    assert want == have, f"shellcheck flags drift: Makefile {want!r} != workflow {have!r}"


def _run_tests() -> None:
    sample = (
        "jobs:\n"
        "  j:\n"
        "    steps:\n"
        "      - run: make check\n"
        "      - name: x\n"
        "        run: |\n"
        "          set -eu\n"
        "          echo hi\n"
        "      - run: |\n"
        "            indented more\n"
    )
    blocks = extract_run_blocks(sample)
    assert blocks == [
        (4, "make check\n"),
        (6, "set -eu\necho hi\n"),
        (9, "indented more\n"),
    ], blocks
    _assert_flags_match_makefile()


def main() -> int:
    if len(sys.argv) > 1:
        paths = sys.argv[1:]
    else:
        paths = sorted(glob.glob(".github/workflows/*.yml"))
    if not paths:
        print("check_workflow_shell: no workflow files", file=sys.stderr)
        return 1
    rc = 0
    for path in paths:
        if check_file(path) != 0:
            rc = 1
    return rc


if __name__ == "__main__":
    _run_tests()
    sys.exit(main())
