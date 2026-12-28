#!/usr/bin/env python3
"""Writes the licences of wgpu-native and of the Rust packages inside its Linux library.

    tools/make_wgpu_notices.py WGPU_SOURCE > packaging/linux/wgpu-licenses.txt

WGPU_SOURCE is a checkout of github.com/gfx-rs/wgpu-native at the version in setup-linux.sh. It needs cargo. Where a
package lets us choose, this takes the MIT licence.
"""
import json
import subprocess
import sys
from pathlib import Path

TARGET = "x86_64-unknown-linux-gnu"


def cargo(*arguments):
    return subprocess.run(["cargo", *arguments, "--locked", "--manifest-path", f"{sys.argv[1]}/Cargo.toml"],
                          check=True, capture_output=True, text=True).stdout


def licence_files(package):
    found = sorted(p for p in Path(package["manifest_path"]).parent.iterdir()
                   if p.is_file() and p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE")))
    mit = [p for p in found if "MIT" in p.name.upper()]
    return mit if mit and " AND " not in package["license"] else found


# Without the packages that only build it, or that only other systems need.
built_in = set(cargo("tree", "--target", TARGET, "--edges", "normal,no-proc-macro", "--prefix", "none", "--format", "{p}").replace(" (*)", "").splitlines())
packages = json.loads(cargo("metadata", "--format-version", "1", "--filter-platform", TARGET))["packages"]
names, without = {}, []
for package in sorted(packages, key=lambda p: p["name"]):
    name = f"{package['name']} v{package['version']}"
    if not any(line == name or line.startswith(name + " ") for line in built_in):
        continue
    files = licence_files(package)
    if not files:
        without.append(f"{name}: {package['license']}, {package['repository']}")
    for file in files:
        names.setdefault(file.read_text(encoding="utf-8").strip(), []).append(name)

print("The licences of wgpu-native, which draws Scritto's window on Linux, and of the Rust packages in it.")
print("Rust's own library, by the Rust project's developers, is in it too, under the MIT licence or Apache 2.0, at our choice.")
if without:
    print("\nThese packages name their licence but come without its text:\n")
    print("\n".join(without))
for text, of in names.items():
    print(f"\n{'=' * 80}\n{', '.join(dict.fromkeys(of))}\n\n{text}")
