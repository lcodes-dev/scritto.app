"""Reads the times of the build of measure.patch. Usage: times.py TAKE.txt... Prints them, and writes times.json next to this file.

For each action: the slowest turn of the window's loop after it, until the next action or the pointer's next stop. A turn is taking the input, saving and reading
in the database, and laying out the whole frame. Drawing that frame is apart, since a computer without a graphics chip does it slowly.
With more than one run, the middle one of their times counts.
"""
import json
import pathlib
import statistics
import sys

runs = []
for path in sys.argv[1:]:
    slowest, name = {}, None
    for line in open(path, errors="replace"):
        if line.startswith("ACTION "):
            name = line[7:].strip()
        elif line.startswith("T "):
            *parts, _ = line.split()[1:]
            takes, desk, frame, drawing = (int(part) / 1e6 for part in parts)
            slowest.setdefault(name, []).append((takes + desk + frame, takes, desk, frame, drawing))
    runs.append(slowest)

times = {}
for name in [name for name in runs[0] if name]:
    work, takes, desk, frame, _ = (statistics.median(values) for values in zip(*(max(run[name]) for run in runs if name in run)))
    times[name] = round(work, 1)
    print(f"{name:32} {work:7.2f} ms   input {takes:6.2f}  database {desk:6.2f}  frame {frame:5.2f}")
turns = [turn for run in runs for turns in run.values() for turn in turns]
drawn = [turn for turn in turns if turn[4] > 1]
print(f"{len(drawn)} frames: layout {statistics.median(turn[3] for turn in drawn):.2f} ms in the middle, drawing on the processor {statistics.median(turn[4] for turn in drawn):.0f} ms")
pathlib.Path(__file__).with_name("times.json").write_text(json.dumps(times, indent=1) + "\n")
