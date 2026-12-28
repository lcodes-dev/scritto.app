#!/usr/bin/env python3
"""Writes core/storage/migrations.blood from go/core/migrations, since Blood can't include a file. Run it in blood/."""
from pathlib import Path

files = sorted(Path("../go/core/migrations").glob("*.sql"))
parts = [
    "/// The database's migrations, in order. Made by tools/make_migrations.py from go/core/migrations; don't edit.\n"
    "namespace core\n\n"
    f"const MIGRATIONS: [str; {len(files)}] = [\n"
]
for file in files:
    text = file.read_text()
    hashes = "#"
    while f'"{hashes}' in text:
        hashes += "#"
    parts.append(f'    // {file.name}\n    r{hashes}"{text}"{hashes}\n')
parts.append("]\n")
Path("core/storage/migrations.blood").write_text("".join(parts))
