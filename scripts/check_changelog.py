#!/usr/bin/env python3
"""Fail a release tag whose CHANGELOG section is missing or has no content.

Usage: check_changelog.py <version> [changelog]   (default CHANGELOG.md)

The section for <version> must exist and carry at least one non-blank,
non-heading line: AGENTS.md requires the section to be non-empty, and a
header-only section must not publish an empty release note. No version
may have two sections: a release commit that adds the section without
renaming `## Unreleased` leaves the old entries behind, and the gate and
the release notes read only the first.
"""

import re
import sys
import unicodedata

# Invisible format runes (Cf) plus the Mn fillers/joiners textbound drops:
# a line of only U+200B/U+034F is blank, and str.strip() keeps U+200B.
_INVISIBLE = frozenset(
    chr(c)
    for c in (
        list(range(0x200B, 0x2010))
        + list(range(0x202A, 0x202F))
        + list(range(0x2060, 0x2070))
        + [0x00AD, 0x034F, 0x061C, 0x115F, 0x1160, 0x17B4, 0x17B5, 0x180E, 0xFEFF]
        + list(range(0xFFF9, 0xFFFC))
    )
)


def _visible(text: str) -> str:
    return "".join(ch for ch in text.strip() if ch not in _INVISIBLE and unicodedata.category(ch) != "Cf")


def section_has_content(text: str, version: str) -> bool:
    in_section = False
    for line in text.splitlines():
        if line == f"## {version}":
            in_section = True
            continue
        if in_section:
            if line.startswith("## "):
                break
            stripped = _visible(line)
            if stripped and not stripped.startswith("#"):
                return True
    return False


def duplicate_versions(text: str) -> list[str]:
    """Versions with more than one `## X.Y.Z` heading, in file order."""
    seen: set[str] = set()
    dupes: list[str] = []
    for line in text.splitlines():
        if not line.startswith("## "):
            continue
        name = line[3:]
        if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", name):
            continue
        if name in seen and name not in dupes:
            dupes.append(name)
        seen.add(name)
    return dupes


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
    dupes = duplicate_versions(text)
    if dupes:
        print(f"check_changelog: CHANGELOG.md has more than one section for {', '.join(dupes)}", file=sys.stderr)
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
    # Invisible-only lines are blank, not content.
    invisible_only = "# Changelog\n\n## 0.2.0\n\n\u200b\n\n## 0.1.1\n"
    assert section_has_content(invisible_only, "0.2.0") is False
    invisible_cgj = "# Changelog\n\n## 0.2.0\n\n\u034f\n\n## 0.1.1\n"
    assert section_has_content(invisible_cgj, "0.2.0") is False
    # A version keeps one section; Unreleased and the header are not versions.
    assert duplicate_versions(populated) == []
    assert duplicate_versions("# Changelog\n\n## Unreleased\n\n- x\n\n## 0.1.1\n\n- y\n") == []
    assert duplicate_versions("# Changelog\n\n## 0.2.0\n\n- a\n\n## 0.1.1\n\n- b\n\n## 0.2.0\n\n- c\n") == ["0.2.0"]
    assert duplicate_versions("# Changelog\n\n## 0.2.0\n\n- a\n\n## 0.2.0\n\n- b\n\n## 0.2.0\n\n- c\n") == ["0.2.0"]
    assert duplicate_versions("# Changelog\n\n## 0.2\n\n- a\n\n## 0.2\n\n- b\n") == []


if __name__ == "__main__":
    _run_tests()
    sys.exit(main())
