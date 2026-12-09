#!/usr/bin/env python3
"""Shellcheck every `run:` block in .github/workflows/*.yml and *.yaml.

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
scalars (`run: |`, optionally `|-`/`|+` and a trailing comment) for
multi-line scripts and plain scalars for one-liners. Folded scalars,
explicit indentation indicators, quoted scalars, and plain multiline are
not used in this repo; an unrecognized run form fails loudly here instead
of being skipped, so a future workflow style cannot silently drop
coverage. (A `run: | # comment` once fell into the plain arm and its body
was silently dropped — shellcheck saw only the comment.)

Usage: check_workflow_shell.py [workflow.yml ...]  (default .github/workflows/*.yml + *.yaml)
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
        # Literal-block header: `|`, `|-`, or `|+`, each optionally followed
        # by a `#` comment; the chomping indicator does not change the lines
        # shellcheck must see. Anything else starting with `|`/`>` (folded
        # `>`, explicit indent `|2`) is a form this extractor must not
        # guess at — the plain arm below would shellcheck the header text
        # and silently drop the body.
        head = rest.split("#", 1)[0].strip() if rest.startswith(("|", ">")) else rest
        if rest[:1] in ("|", ">") and head not in ("|", "|-", "|+"):
            raise ValueError(f"line {lineno}: unsupported run: block style {rest!r}")
        if head in ("|", "|-", "|+"):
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
        elif rest[:1] in ("'", '"'):
            # Quoted scalar: shellcheck would see the quote characters, not
            # the script; fail loudly instead of linting the wrong text.
            raise ValueError(f"line {lineno}: unsupported run: quoted scalar {rest!r}")
        else:
            # Plain one-line run: value (may carry a trailing comment shell
            # would ignore; shellcheck sees the same text either way). A
            # following line indented past the `run:` key is a multiline
            # plain scalar whose folded tail would execute unchecked.
            # `indent` above is already the `run:` key column (measured
            # after the optional `- ` was stripped).
            key_indent = indent
            j = i + 1
            while j < len(lines) and lines[j].strip() == "":
                j += 1
            if j < len(lines) and len(lines[j]) - len(lines[j].lstrip()) > key_indent:
                raise ValueError(f"line {lineno}: unsupported run: plain multiline scalar")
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
    timeout_errors = _job_timeout_errors(text)
    if timeout_errors:
        for error in timeout_errors:
            print(f"{path}: {error}", file=sys.stderr)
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
    # An unreadable Makefile must fail the drift check, never pass it:
    # returning here silently dropped the flag-drift assertion whenever
    # the script ran outside the checkout root.
    with open("Makefile", encoding="utf-8") as fh:
        text = fh.read()
    want = None
    for line in text.splitlines():
        if "--enable=" in line and "internal/remote" in line:
            want = line.split("--enable=", 1)[1].split()[0]
            break
    have = SHELLCHECK_FLAGS[-1].split("=", 1)[1]
    assert want == have, f"shellcheck flags drift: Makefile {want!r} != workflow {have!r}"


def _job_timeout_errors(text: str) -> "list[str]":
    """Check timeout-minutes on four-space job keys in the workflows here.

    Runner jobs require a timeout. Reusable workflow calls delegate timeout
    settings to the called workflow and cannot set timeout-minutes.
    """
    errors: "list[str]" = []
    current: "str | None" = None
    has_timeout = False
    calls_workflow = False

    def check_job() -> None:
        if current is None:
            return
        if calls_workflow and has_timeout:
            errors.append(f"job {current} calls a reusable workflow and cannot set timeout-minutes")
        elif not calls_workflow and not has_timeout:
            errors.append(f"job {current} has no timeout-minutes (6h default)")

    in_jobs = False
    for line in text.splitlines():
        if line.startswith("jobs:"):
            in_jobs = True
            continue
        if in_jobs and line and not line[0].isspace():
            break
        if not in_jobs:
            continue
        stripped = line.lstrip()
        if stripped.startswith("#"):
            continue
        indent = len(line) - len(stripped)
        code = stripped.split("#", 1)[0].rstrip()
        if indent == 2 and code.endswith(":") and not stripped.startswith("-"):
            check_job()
            current = code[:-1].strip()
            has_timeout = False
            calls_workflow = False
        elif indent == 4 and stripped.startswith("timeout-minutes:"):
            has_timeout = True
        elif indent == 4 and stripped.startswith("uses:"):
            calls_workflow = True
    check_job()
    return errors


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
    # Block headers with a trailing comment or chomping indicator still
    # extract their body (see extract_run_blocks).
    for header in ("| # comment", "|-", "|+ # c"):
        hdr = (
            "jobs:\n  j:\n    steps:\n"
            f"      - run: {header}\n          echo hi\n"
        )
        assert extract_run_blocks(hdr) == [(4, "echo hi\n")], header
    # Forms this extractor does not model fail loudly, never silently
    # shellcheck the header text and drop the body.
    for bad in (
        "      - run: >\n          echo hi\n",
        "      - run: |2\n          echo hi\n",
        "      - run: 'echo hi'\n",
        "      - run: echo hi;\n          echo folded\n",
    ):
        try:
            extract_run_blocks("jobs:\n  j:\n    steps:\n" + bad)
        except ValueError:
            pass
        else:
            raise AssertionError(f"unsupported run form extracted silently: {bad!r}")
    # Runner jobs require a timeout, while reusable workflow calls forbid it.
    timed = (
        "jobs:\n  a:\n    timeout-minutes: 5\n  b:\n    timeout-minutes: 5\n"
    )
    assert _job_timeout_errors(timed) == []
    reusable = "jobs:\n  a:\n    uses: org/repo/.github/workflows/build.yml@v1\n"
    assert _job_timeout_errors(reusable) == []
    assert _job_timeout_errors(reusable + "    timeout-minutes: 5\n") == [
        "job a calls a reusable workflow and cannot set timeout-minutes"
    ]
    untimed = "jobs:\n  a:\n    timeout-minutes: 5\n  b:\n    runs-on: x\n"
    assert _job_timeout_errors(untimed) == ["job b has no timeout-minutes (6h default)"]
    # A trailing comment on the job-id line must not hide the job from
    # the scan, and a nested `timeout-minutes:` (e.g. under `strategy:`)
    # must not false-pass a job that has no job-level timeout.
    assert _job_timeout_errors(
        "jobs:\n  a: # main build\n    runs-on: x\n"
        "  b:\n    timeout-minutes: 5\n"
    ) == ["job a has no timeout-minutes (6h default)"]
    assert _job_timeout_errors(
        "jobs:\n  a:\n    runs-on: x\n    strategy:\n"
        "      timeout-minutes: 5\n"
    ) == ["job a has no timeout-minutes (6h default)"]
    _assert_flags_match_makefile()


def main() -> int:
    if len(sys.argv) > 1:
        paths = sys.argv[1:]
    else:
        paths = sorted(
            glob.glob(".github/workflows/*.yml")
            + glob.glob(".github/workflows/*.yaml")
        )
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
