#!/usr/bin/env python3
"""Emit a CycloneDX SBOM (JSON) for the modules compiled into rvm-gauntlet.

Stdlib only: module list from `go list -deps` unioned over every release
target (PLATFORMS below: a host-only listing omits darwin-only modules
and claims linux-only ones for every shipped binary), SHA-256 hashes
decoded from the h1: entries in go.sum (so the inventory is exactly
what the build verified), license per module from its LICENSE/COPYING
file. No network, no timestamp field: identical go.mod/go.sum yield
identical bytes.
Usage: make-sbom.py <output.json> <version>
"""

import base64
import json
import os
import re
import subprocess
import sys
import uuid

MAIN = "github.com/maci0/rvm-gauntlet"

# Release targets (`make release`): the SBOM covers every shipped binary,
# so the module set is the union over all of them, not the build host's.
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
    # go.sum is the verified inventory the SBOM claims to reflect; a missing
    # or unreadable go.sum must fail the release, not silently emit an SBOM
    # with no hashes.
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
    # Union over PLATFORMS with GOOS/GOARCH pinned per invocation: the
    # ambient (or Makefile-exported host) target must not narrow the
    # inventory to one OS, and `go list` for a foreign target still
    # resolves Module.Dir from the shared module cache.
    # GOFLAGS is rebuilt, not inherited: ambient tags/flags (e.g. a plain
    # `go test` without ts_omit_*) would claim modules the shipped binary
    # omits (tailscale.com/client/web + web-client-prebuilt JS assets) or
    # drop modules it ships. The Makefile exports the shipped -tags set,
    # so preserve any -tags= value it (or the caller) supplied verbatim
    # and pin -mod=readonly; no ambient tag set means no tags, matching a
    # plain `go list`. GOWORK/GOENV likewise pinned off so a stray
    # workspace or `go env -w` cannot add/replace modules.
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
             "./cmd/rvm-gauntlet"],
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
        # Fail the release rather than ship an inventory a scanner cannot
        # use: every compiled module must carry a classified license and
        # the go.sum-verified hash (missing go.sum already fails above).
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
