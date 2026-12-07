#!/usr/bin/env python3
"""Fail a release tag whose CHANGELOG section is missing or has no content.

Usage: check_changelog.py <version> [changelog]   (default CHANGELOG.md)

The section for <version> must exist and carry at least one non-blank,
non-heading line: AGENTS.md requires the section to be non-empty, and a
header-only section must not publish an empty release note.
"""

import re
import sys


def section_has_content(text: str, version: str) -> bool:
    in_section = False
    for line in text.splitlines():
        if line == f"## {version}":
            in_section = True
            continue
        if in_section:
            if line.startswith("## "):
                break
            stripped = line.strip()
            if stripped and not stripped.startswith("#"):
                return True
    return False


def main() -> int:
    if len(sys.argv) not in (2, 3):
        print("usage: check_changelog.py <version> [changelog]", file=sys.stderr)
        return 2
    version = sys.argv[1]
    path = sys.argv[2] if len(sys.argv) == 3 else "CHANGELOG.md"
    try:
        with open(path, encoding="utf-8") as fh:
            text = fh.read()
    except OSError as exc:
        print(f"check_changelog: {exc}", file=sys.stderr)
        return 1
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version):
        print(f"check_changelog: version {version!r} is not X.Y.Z", file=sys.stderr)
        return 1
    if not section_has_content(text, version):
        print(f"check_changelog: CHANGELOG.md has no non-empty section for {version}", file=sys.stderr)
        return 1
    return 0


def _run_tests() -> None:
    populated = "# Changelog\n\n## 0.2.0\n\n### Fixed\n\n- a fix\n\n## 0.1.1\n"
    assert section_has_content(populated, "0.2.0")
    assert section_has_content(populated, "0.1.1") is False  # missing
    header_only = "# Changelog\n\n## 0.2.0\n\n## 0.1.1\n\n- x\n"
    assert section_has_content(header_only, "0.2.0") is False
    heading_only = "# Changelog\n\n## 0.2.0\n\n### Fixed\n\n## 0.1.1\n"
    assert section_has_content(heading_only, "0.2.0") is False
    blank_only = "# Changelog\n\n## 0.2.0\n\n\n## 0.1.1\n"
    assert section_has_content(blank_only, "0.2.0") is False
    eof_section = "# Changelog\n\n## 0.1.1\n\n- x\n"
    assert section_has_content(eof_section, "0.1.1")
    assert not section_has_content(eof_section, "0.2.0")
    assert not section_has_content(eof_section, "0.1")  # prefix is not a section



if __name__ == "__main__":
    _run_tests()
    sys.exit(main())
