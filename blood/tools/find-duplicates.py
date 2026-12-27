#!/usr/bin/env python3
"""Finds code written twice in the Blood packages: runs of the same tokens in two places, and functions with one name.

    find-duplicates.py [LENGTH]

LENGTH is how many tokens in a row count as the same code (60 by default, about 5 lines). Names count, so code that
was copied and renamed can escape it: read the new code too. `ui`, which is Blood's, isn't looked at.
"""
import re, sys
from collections import defaultdict
from pathlib import Path

BLOOD = Path(__file__).resolve().parent.parent
LENGTH = int(sys.argv[1]) if len(sys.argv) > 1 else 60
TOKEN = re.compile(r'"(?:\\.|[^"\\])*"|\w+|[^\w\s]')


def main():
    files, places, functions = {}, defaultdict(list), defaultdict(list)
    for path in sorted(BLOOD.rglob("*.blood")):
        name = str(path.relative_to(BLOOD))
        if name.startswith(("ui/", ".blood/")) or name.endswith(("package.blood", "icon_paths.blood", "theme_colors.blood")):
            continue
        tokens = []
        for number, line in enumerate(path.read_text().splitlines(), 1):
            code = line.split("//")[0] if line.lstrip().startswith("//") else line
            tokens += [(token, number) for token in TOKEN.findall(code)]
            if found := re.match(r"(?:pub |priv )?fn (\w+)[(<]", line):
                functions[found[1]].append(f"{name}:{number}")
        files[name] = tokens
        for at in range(len(tokens) - LENGTH + 1):
            places[" ".join(token for token, _ in tokens[at:at + LENGTH])].append((name, at))
    said = set()
    for found in places.values():
        for (one, a), (other, b) in zip(found, found[1:]):
            # A longer run is said once, where it starts.
            before = a > 0 and b > 0 and files[one][a - 1][0] == files[other][b - 1][0]
            if before or (one, a, other, b) in said:
                continue
            said.add((one, a, other, b))
            size = LENGTH
            while a + size < len(files[one]) and b + size < len(files[other]) and files[one][a + size][0] == files[other][b + size][0]:
                size += 1
            print(f"{size:4} tokens the same: {one}:{files[one][a][1]} and {other}:{files[other][b][1]}")
    for name, found in functions.items():
        if len(found) > 1 and name not in ("main", "on", "draw"):
            print(f"  fn {name}: {', '.join(found)}")


main()
