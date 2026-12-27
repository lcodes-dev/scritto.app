#!/usr/bin/env python3
"""Compares the Blood app's pages with the pictures of the Go app.

    compare.py APP OUT [NAME ...]

APP is the built scrittoapp. For each picture in PICTURES (or those whose name contains a NAME) it saves the page in
OUT and prints how much of it differs from reference/go-app: the part of the pixels more than 32 of 255 away, and how
far the pixels are apart on average. With --sheets it also saves both next to each other.
"""
import os, shlex, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import numpy as np
from PIL import Image

HERE = Path(__file__).resolve().parent
BLOOD = HERE.parent
REFERENCE = BLOOD.parent / "reference" / "go-app"

# Each picture, and what the window has to be told to show it.
PICTURES = [
    (shlex.split(line)[0], shlex.split(line)[1:])
    for line in (HERE / "pictures.txt").read_text().splitlines() if line and not line.startswith("#")
]


def compare(app, out, sheets, name, options, look):
    reference = REFERENCE / f"{name}-{look}.webp"
    if not reference.exists():
        return None
    ours = out / f"{name.replace('/', '-')}-{look}.png"
    theirs = Image.open(reference).convert("RGB")
    command = [app, "--demo", f"demo/{name}.json", "--size", f"{theirs.width // 2},{theirs.height // 2}", "--picture", str(ours), *options]
    run = subprocess.run(command + (["--dark"] if look == "dark" else []), cwd=BLOOD, capture_output=True, text=True)
    if run.returncode or not ours.exists():
        return f"{name}-{look}: no picture. {run.stdout[-300:]}{run.stderr[-300:]}"
    drawn = Image.open(ours).convert("RGB")
    if drawn.size != theirs.size:
        return f"{name}-{look}: {drawn.size}, not {theirs.size}"
    apart = np.abs(np.asarray(drawn, np.int16) - np.asarray(theirs, np.int16)).max(2)
    if sheets:
        sheet = Image.new("RGB", (theirs.width * 2 + 40, theirs.height), "#888")
        sheet.paste(theirs, (0, 0))
        sheet.paste(drawn, (theirs.width + 40, 0))
        sheet.save(out / f"{name.replace('/', '-')}-{look}-both.png", compress_level=1)
    return f"{(apart > 32).mean() * 100:6.2f}% differ, {apart.mean():5.2f} apart  {name}-{look}"


def main():
    words = [word for word in sys.argv[1:] if word != "--sheets"]
    app, out, wanted = os.path.abspath(words[0]), Path(words[1]), words[2:]
    out.mkdir(parents=True, exist_ok=True)
    jobs = [(name, options, look) for name, options in PICTURES for look in ("light", "dark") if not wanted or any(word in name for word in wanted)]
    with ThreadPoolExecutor(max(os.cpu_count() // 2, 1)) as pool:
        for line in pool.map(lambda job: compare(app, out, "--sheets" in sys.argv, *job), jobs):
            if line:
                print(line)


main()
