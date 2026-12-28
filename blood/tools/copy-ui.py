#!/usr/bin/env python3
"""Copies Blood's own `ui` package into blood/ui, without its tests, examples and the systems Scritto isn't for.

    copy-ui.py BLOOD_SOURCE TO

BLOOD_SOURCE is a checkout of github.com/anomalyco/blood, such as ~/.blood/src/v0.0.26. To move to a newer Blood, see
blood/ui/README.md.
"""
import re, shutil, sys
from pathlib import Path

LEFT_OUT = shutil.ignore_patterns("*_tests.*", "*test*", "smoke*", "AGENTS.md", "README.md", "build-*.sh", "app", "inbox",
                                  "examples", "terminal", "web", "win", "android", "ios")


def main():
    source, to = Path(sys.argv[1]), Path(sys.argv[2])
    shutil.copytree(source / "pkg/ui", to, ignore=LEFT_OUT)
    for name in ("LICENSE", "THIRD-PARTY-NOTICES.md", "UNICODE-LICENSE.txt"):
        shutil.copy(source / name, to)
    for path in to.rglob("package.blood"):
        text = path.read_text()
        # Its own parts are members of our workspace. The others are fetched.
        text = re.sub(r'Dep \{ name: "(?!ui\.)([a-z_.]+)" \}', r'Dep { name: "\1", source: .Blood }', text)
        text = re.sub(r"    batches: \[.*?\n    \]\n", "", text, flags=re.S)
        text = re.sub(r"    test_deps:.*\n", "", text)
        text = re.sub(r"\n *(// Zero-external-DLL[^\n]*\n *)?windows: Link \{.*?\n        \}", "", text, flags=re.S)
        path.write_text(text)


main()
