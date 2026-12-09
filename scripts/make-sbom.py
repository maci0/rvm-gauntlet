#!/usr/bin/env python3
"""Emit a CycloneDX SBOM (JSON) for the modules compiled into sortie.

Stdlib only: modules from `go list -deps` unioned over PLATFORMS (a
host-only listing omits darwin-only modules and claims linux-only ones
for every binary), SHA-256 hashes decoded from go.sum h1: entries (the
inventory the build verified), license from each module's
LICENSE/COPYING file. No network, no timestamp: identical go.mod/go.sum
yield identical bytes.
Usage: make-sbom.py <output.json> <version>
"""

import base64
import json
import os
import re
import subprocess
import sys
import uuid

MAIN = "github.com/maci0/sortie"

# Release targets (`make release`); the SBOM covers every shipped binary.
PLATFORMS = (
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
)

# (pattern, SPDX id), checked in order; AGPL before GPL, LGPL before GPL.
LICENSE_RULES = [
    (r"AGPL|Affero General Public", "AGPL-3.0-or-later"),
    (r"LGPL|Lesser General Public", "LGPL-3.0-or-later"),
    (r"GPL|General Public License", "GPL-3.0-or-later"),
    (r"Apache License|Apache-2\.0|Licensed under the Apache", "Apache-2.0"),
    (r"Redistribution and use in source and binary forms.*?Neither the name", "BSD-3-Clause"),
    (r"Redistribution and use in source and binary forms", "BSD-2-Clause"),
    (r"ISC License|Permission to use, copy, modify", "ISC"),
    (r"MIT License|Permission is hereby granted, free of charge", "MIT"),
    (r"Mozilla Public License|MPL-2\.0", "MPL-2.0"),
    (r"Boost Software License", "BSL-1.0"),
]


def classify(text: str) -> "str | None":
    head = text[:8192]
    for pat, spdx in LICENSE_RULES:
        if re.search(pat, head, re.S):
            return spdx
    return None


def module_license(mod_dir: str) -> "str | None":
    try:
        names = sorted(os.listdir(mod_dir))
    except OSError:
        return None
    for name in names:
        low = name.lower()
        # LICENSE_test.go etc. are not license files; NOTICE alone is not one either.
        if not low.startswith(("license", "licence", "copying")) or low.endswith(".go"):
            continue
        path = os.path.join(mod_dir, name)
        if not os.path.isfile(path):
            continue
        try:
            with open(path, encoding="utf-8", errors="replace") as fh:
                return classify(fh.read())
        except OSError:
            return None
    return None


def go_sum_hashes() -> "dict[tuple[str, str], str]":
    hashes = {}
    # A missing or unreadable go.sum fails the release, never a hashless SBOM.
    with open("go.sum", encoding="utf-8") as fh:
        for line in fh:
            parts = line.split()
            if len(parts) != 3 or not parts[2].startswith("h1:"):
                continue
            mod, ver, h1 = parts
            if ver.endswith("/go.mod"):
                continue
            try:
                digest = base64.b64decode(h1[3:]).hex()
            except Exception:
                continue
            if len(digest) == 64:
                hashes[(mod, ver)] = digest
    return hashes


def compiled_modules() -> "dict[str, tuple[str, str]]":
    # GOOS/GOARCH pinned per PLATFORMS entry so the ambient target cannot
    # narrow the inventory; a foreign target still resolves Module.Dir from
    # the shared module cache. GOFLAGS is rebuilt, not inherited, so ambient
    # flags cannot claim modules the binary omits (tailscale.com/client/web,
    # web-client-prebuilt) or drop ones it ships: keep only a supplied
    # -tags= (the Makefile exports the shipped set; none means no tags) and
    # pin -mod=readonly. GOWORK/GOENV off so a stray workspace or
    # `go env -w` cannot add/replace modules.
    tags = ""
    m = re.search(r"(?:^|\s)-tags=([^\s]+)", os.environ.get("GOFLAGS", ""))
    if m:
        tags = " -tags=" + m.group(1)
    mods = {}
    for goos, goarch in PLATFORMS:
        env = dict(
            os.environ,
            GOOS=goos,
            GOARCH=goarch,
            GOFLAGS="-mod=readonly" + tags,
            GOWORK="off",
            GOENV="off",
        )
        out = subprocess.run(
            ["go", "list", "-deps", "-f",
             "{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}",
             "./cmd/sortie"],
            capture_output=True, text=True, encoding="utf-8", check=True, env=env,
        ).stdout
        for line in out.splitlines():
            parts = line.split("|", 2)
            if len(parts) != 3 or parts[0] == MAIN:
                continue
            mods.setdefault(parts[0], (parts[1], parts[2]))
    return mods


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: make-sbom.py <output.json> <version>", file=sys.stderr)
        return 2
    out_path, version = sys.argv[1], sys.argv[2]
    hashes = go_sum_hashes()
    components = []
    for path, (ver, mod_dir) in sorted(compiled_modules().items()):
        spdx = module_license(mod_dir)
        lic = ({"id": spdx} if spdx else {"name": "NOASSERTION"})
        comp = {
            "type": "library",
            "bom-ref": "pkg:golang/%s@%s" % (path, ver),
            "name": path,
            "version": ver,
            "purl": "pkg:golang/%s@%s" % (path, ver),
            "licenses": [{"license": lic}],
        }
        digest = hashes.get((path, ver))
        if digest:
            comp["hashes"] = [{"alg": "SHA-256", "content": digest}]
        # Every compiled module needs a classified license and a go.sum
        # hash, else the release fails rather than ship an unusable inventory.
        if spdx is None or digest is None:
            print(
                "make-sbom: %s %s: %s"
                % (
                    path,
                    ver,
                    "no license classified"
                    if spdx is None
                    else "no go.sum hash",
                ),
                file=sys.stderr,
            )
            return 1
        components.append(comp)
    root_ref = "pkg:golang/%s@v%s" % (MAIN, version)
    payload = {
        "bomFormat": "CycloneDX",
        "specVersion": "1.6",
        "serialNumber": "urn:uuid:" + str(uuid.uuid5(
            uuid.NAMESPACE_URL, MAIN + "@" + version + ":" + ",".join(c["purl"] for c in components))),
        "version": 1,
        "metadata": {"component": {
            "type": "application", "bom-ref": root_ref, "name": MAIN, "version": version,
        }},
        "components": components,
        "dependencies": [{
            "ref": root_ref,
            "dependsOn": sorted(c["purl"] for c in components),
        }],
    }
    with open(out_path, "w", encoding="utf-8", newline="\n") as fh:
        json.dump(payload, fh, indent=2, sort_keys=True)
        fh.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
