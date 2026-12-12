"""Check repository-local Markdown links and SVG theme consistency offline."""

import re
import subprocess
import sys
import xml.etree.ElementTree as ET
from collections.abc import Iterator
from functools import cache
from html import unescape
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]
SVG = "{http://www.w3.org/2000/svg}"
DEST = r'(?:<([^>]+)>|((?:[^\s()]|\([^()\s]*\))+))'
LINK = re.compile(r"(?<!\\)\]\(\s*" + DEST + r"""(?:\s+["'][^\n]*?["'])?\s*\)""")
DEFINITION = re.compile(r"^ {0,3}\[[^\]]+\]:\s*" + DEST)
FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})(.*)$")
HEADING = re.compile(r"^ {0,3}#{1,6}[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$")
HTML_TAG = re.compile(r"<[a-zA-Z][\w-]*\s[^>]*>")
HTML_ATTR = re.compile(r"""\s(href|src|srcset|id|name)=["']([^"']+)["']""")
PAINT = {"fill", "stroke", "color", "stop-color"}


@cache
def markdown_lines(path: Path) -> list[tuple[int, str]]:
    lines = []
    fence = ""
    source = re.sub(
        r"<!--.*?-->", lambda match: "\n" * match[0].count("\n"),
        path.read_text(encoding="utf-8"), flags=re.S,
    )
    for number, line in enumerate(source.splitlines(), 1):
        marker = FENCE.match(line)
        if fence:
            if marker and marker[1].startswith(fence) and not marker[2].strip():
                fence = ""
        elif marker:
            fence = marker[1]
        else:
            lines.append((number, line))
    return lines


@cache
def anchors(path: Path) -> set[str]:
    result: set[str] = set()
    headings: set[str] = set()
    previous = ""
    for _, line in markdown_lines(path):
        heading = HEADING.match(line)
        label = heading[1] if heading else ""
        if previous and re.fullmatch(r" {0,3}(?:=+|-+)\s*", line):
            label = previous.strip()
        if label:
            label = LINK.sub("]", label)
            label = re.sub(r"<[^>]+>", "", label)
            slug = re.sub(r"[^\w -]", "", unescape(label).lower()).replace(" ", "-")
            anchor = slug
            suffix = 1
            while anchor in headings:
                anchor = f"{slug}-{suffix}"
                suffix += 1
            headings.add(anchor)
        for tag in HTML_TAG.finditer(line):
            result.update(value for attr, value in HTML_ATTR.findall(tag[0]) if attr in ("id", "name"))
        previous = line
    return result | headings


def links(line: str) -> Iterator[str]:
    # Mask code spans without discarding links whose labels contain code.
    line = re.sub(r"(?<!`)(`+)(?!`).*?(?<!`)\1(?!`)", "", line)
    for match in LINK.finditer(line):
        yield match[1] or match[2]
    definition = DEFINITION.match(line)
    if definition:
        yield definition[1] or definition[2]
    for tag in HTML_TAG.finditer(line):
        for attr, value in HTML_ATTR.findall(tag[0]):
            if attr in ("href", "src"):
                yield value
            elif attr == "srcset":
                if value.startswith("data:"):
                    continue
                for candidate in value.split(","):
                    if fields := candidate.split():
                        yield fields[0]


def check_links(root: Path, source: Path) -> Iterator[str]:
    resolved_root = root.resolve()
    for number, line in markdown_lines(source):
        for link in links(line):
            location = f"{source.relative_to(root)}:{number}"
            try:
                url = urlsplit(unescape(link))
            except ValueError:
                yield f"{location}: invalid link {link}"
                continue
            if url.scheme or url.netloc:
                continue
            path = unquote(url.path)
            target = source.parent / path if path else source
            if path.startswith("/"):
                target = root / path.lstrip("/")
            target = target.resolve()
            if not target.is_relative_to(resolved_root) or not target.exists():
                yield f"{location}: missing local target {link}"
            elif url.fragment and target.suffix.lower() == ".md":
                if unquote(url.fragment) not in anchors(target):
                    yield f"{location}: missing Markdown anchor {link}"


def svg_structure(element: ET.Element) -> tuple[object, ...]:
    return (
        element.tag,
        {key: value for key, value in element.attrib.items() if key not in PAINT},
        (element.text or "").strip(),
        (element.tail or "").strip(),
        [svg_structure(child) for child in element],
    )


def has_backdrop(svg: ET.Element) -> bool:
    backdrop = svg.find(f"{SVG}rect")
    if backdrop is None:
        return False
    if any(not svg.get(axis) or backdrop.get(axis) != svg.get(axis) for axis in ("width", "height")):
        return False
    if any(backdrop.get(attr, "0") != "0" for attr in ("x", "y")) or "transform" in backdrop.attrib:
        return False
    if any(backdrop.get(attr, "1") != "1" for attr in ("opacity", "fill-opacity")):
        return False
    fill = backdrop.get("fill", "")
    if re.fullmatch(r"#[\da-fA-F]{6}", fill):
        return True
    match = re.fullmatch(r"url\(#([\w-]+)\)", fill)
    if not match:
        return False
    gradient = svg.find(f"{SVG}defs/{SVG}linearGradient[@id='{match[1]}']")
    stops = [] if gradient is None else gradient.findall(f"{SVG}stop")
    return bool(stops) and all(
        re.fullmatch(r"#[\da-fA-F]{6}", stop.get("stop-color", ""))
        and stop.get("stop-opacity", "1") == "1" for stop in stops
    )


def check_svgs(root: Path, paths: set[Path]) -> Iterator[str]:
    assets = root / "docs/assets"
    svgs = {}
    for path in sorted(paths):
        if path.suffix != ".svg" or not path.is_relative_to(assets):
            continue
        try:
            svg = ET.parse(path).getroot()
        except ET.ParseError as error:
            yield f"{path.relative_to(root)}: invalid SVG XML ({error})"
            continue
        if svg.tag != f"{SVG}svg":
            yield f"{path.relative_to(root)}: missing SVG root"
            continue
        svgs[path] = svg
        if path.parent == assets / "diagrams" and not path.stem.endswith(("-light", "-dark")):
            if not has_backdrop(svg):
                yield f"{path.relative_to(root)}: shared diagram needs an opaque backdrop"
    for path, svg in svgs.items():
        stem, _, theme = path.stem.rpartition("-")
        if theme not in ("light", "dark"):
            continue
        other = "dark" if theme == "light" else "light"
        peer = path.with_name(f"{stem}-{other}.svg")
        if peer not in svgs:
            yield f"{path.relative_to(root)}: missing valid theme counterpart {peer.name}"
        elif theme == "light" and svg_structure(svg) != svg_structure(svgs[peer]):
            yield f"{path.relative_to(root)}: geometry or content differs from {peer.name}"


def main() -> int:
    files = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.md", "docs/assets"],
        cwd=ROOT,
    )
    paths = {ROOT / name for name in files.decode("utf-8").split("\0") if name}
    paths = {path for path in paths if path.is_file()}
    errors = [
        error for path in sorted(paths) if path.suffix == ".md"
        for error in check_links(ROOT, path)
    ]
    errors.extend(check_svgs(ROOT, paths))
    for error in errors:
        print(error, file=sys.stderr)
    return int(bool(errors))


if __name__ == "__main__":
    sys.exit(main())
