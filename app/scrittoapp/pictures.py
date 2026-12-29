#!/usr/bin/env python3
"""Draws every page of the app with example data, and says which look different from pictures drawn earlier.

    pictures.py APP OUT [--with EARLIER] [NAME ...]

APP is the built scrittoapp. Each picture in pictures.txt (or those whose name contains a NAME) is saved in OUT, light and
dark. EARLIER is the OUT of another run, such as one from before a change. For each picture that isn't the same there, it
prints the part of the pixels more than 32 of 255 away and how far the pixels are apart on average, and saves both next to
each other.
"""
import argparse, os, shlex, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import numpy as np
from PIL import Image

HERE = Path(__file__).resolve().parent
# Each picture, and what the window has to be told to show it.
PICTURES = [
    (shlex.split(line)[0], shlex.split(line)[1:])
    for line in (HERE / "pictures.txt").read_text().splitlines() if line and not line.startswith("#")
]


def draw(app, out, earlier, name, options, look):
    """Saves a picture. Returns what is wrong with it, or None."""
    file = f"{name.replace('/', '-')}-{look}.png"
    command = [app, "--demo", f"demo/{name}.json", "--size", "1280,860", *options, "--picture", str(out / file)]
    run = subprocess.run(command + (["--dark"] if look == "dark" else []), cwd=HERE.parent, capture_output=True, text=True)
    if run.returncode or not (out / file).exists():
        return f"{name}-{look}: no picture. {run.stdout[-300:]}{run.stderr[-300:]}"
    if not earlier:
        return None
    if not (earlier / file).exists():
        return f"{name}-{look}: not drawn earlier"
    now, before = (Image.open(folder / file).convert("RGB") for folder in (out, earlier))
    if now.size != before.size:
        return f"{name}-{look}: {now.size}, and {before.size} earlier"
    apart = np.abs(np.asarray(now, np.int16) - np.asarray(before, np.int16)).max(2)
    if not apart.any():
        return None
    both = Image.new("RGB", (now.width * 2 + 40, now.height), "#888")
    both.paste(before, (0, 0))
    both.paste(now, (now.width + 40, 0))
    both.save(out / file.replace(".png", "-both.png"), compress_level=1)
    return f"{(apart > 32).mean() * 100:6.2f}% differ, {apart.mean():5.2f} apart  {name}-{look}"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("app", type=os.path.abspath)
    parser.add_argument("out", type=lambda folder: Path(folder).resolve())
    parser.add_argument("names", nargs="*")
    parser.add_argument("--with", dest="earlier", type=lambda folder: Path(folder).resolve())
    asked = parser.parse_intermixed_args()
    asked.out.mkdir(parents=True, exist_ok=True)
    jobs = [(name, options, look) for name, options in PICTURES for look in ("light", "dark") if not asked.names or any(word in name for word in asked.names)]
    with ThreadPoolExecutor(max(os.cpu_count() // 2, 1)) as pool:
        wrong = [line for line in pool.map(lambda job: draw(asked.app, asked.out, asked.earlier, *job), jobs) if line]
    print("\n".join([*wrong, f"{len(jobs)} pictures, {len(wrong)} to look at"]))
    sys.exit(bool(wrong))


main()
