import unittest
from pathlib import Path
from tempfile import TemporaryDirectory

from check_docs import SVG, check_links, check_svgs


class DocsCheckTest(unittest.TestCase):
    def test_local_links_and_anchors(self) -> None:
        with TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "subdir").mkdir()
            root = root / "subdir" / ".."
            source = root / "README.md"
            (root / "page name.md").write_text(
                "## Using `sortie`\n## Using `sortie`\n", encoding="utf-8",
            )
            source.write_text(
                "# Home\n"
                "[valid](page%20name.md#using-sortie-1)\n"
                "[invalid](<page name.md#missing>)\n"
                "[asset]: missing.svg\n"
                '<img src="missing.png">\n'
                "[external](https://example.org/missing)\n"
                "`[example](missing.md)`\n"
                "~~~md\n"
                "[example](missing.md)\n"
                "~~~\n"
                "[same page](#home)\n"
                "[outside](../)\n",
                encoding="utf-8",
            )
            self.assertEqual(list(check_links(root, source)), [
                "README.md:3: missing Markdown anchor page name.md#missing",
                "README.md:4: missing local target missing.svg",
                "README.md:5: missing local target missing.png",
                "README.md:12: missing local target ../",
            ])

    def test_svg_theme_geometry_and_shared_backdrop(self) -> None:
        with TemporaryDirectory() as directory:
            root = Path(directory)
            assets = root / "docs/assets/diagrams"
            assets.mkdir(parents=True)
            light = assets / "paired-light.svg"
            dark = assets / "paired-dark.svg"
            shared = assets / "shared.svg"
            paths = {light, dark, shared}
            svg = f'<svg xmlns="{SVG[1:-1]}" width="10" height="10">{{}}</svg>'
            backdrop = '<rect width="10" height="10" fill="#123456"/>'
            light.write_text(svg.format('<text fill="#112233">Step</text>'), encoding="utf-8")
            dark.write_text(svg.format('<text fill="#aabbcc">Step</text>'), encoding="utf-8")
            shared.write_text(svg.format(backdrop), encoding="utf-8")
            self.assertEqual(list(check_svgs(root, paths)), [])
            self.assertIn("missing valid theme counterpart", next(check_svgs(root, {light})))
            dark.write_text(svg.format('<text x="1" fill="#aabbcc">Step</text>'), encoding="utf-8")
            shared.write_text(svg.format(backdrop.replace('width="10"', 'width="9"')), encoding="utf-8")
            self.assertEqual(list(check_svgs(root, paths)), [
                "docs/assets/diagrams/shared.svg: shared diagram needs an opaque backdrop",
                "docs/assets/diagrams/paired-light.svg: geometry or content differs from paired-dark.svg",
            ])


if __name__ == "__main__":
    unittest.main()
