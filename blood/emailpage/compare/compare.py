#!/usr/bin/env python3
"""Compares our places with Chromium's: line breaks, places of boxes and pictures, and colours.
   compare.py OUT_FOLDER [NAME_PART] [-v]"""
import glob, json, os, re, sys

args = [a for a in sys.argv[1:] if a != '-v']
verbose = '-v' in sys.argv
out, part = args[0], args[1] if len(args) > 1 else ''
NEAR = 2.0


def squeeze(text):
    return re.sub(r'\s+', '', text).lower()


def letters(places):
    """Every letter that isn't a space, with the piece it is in, in reading order."""
    return [(c, i) for i, t in enumerate(places['texts']) for c in squeeze(t['text'])]


def middle(t):
    return t['y'] + t['h'] / 2


def lines(places):
    """The numbers of the letters that start a line."""
    starts, before, n = set(), None, 0
    for t in places['texts']:
        text = squeeze(t['text'])
        if not text:
            continue
        if before is None or abs(middle(t) - middle(before)) > 5 or t['x'] < before['x'] - 0.5:
            starts.add(n)
        n += len(text)
        before = t
    return starts


def color(text):
    numbers = [float(x) for x in re.findall(r'[\d.]+', text or '')]
    return tuple(numbers + [1.0] * (4 - len(numbers))) if len(numbers) >= 3 else (0, 0, 0, 0)


def same_color(a, b):
    a, b = color(a), color(b)
    return a[3] == b[3] == 0 or all(abs(x - y) <= 2 for x, y in zip(a[:3], b[:3])) and abs(a[3] - b[3]) < 0.02


def distance(a, b):
    return max(abs(a['x'] - b['x']), abs(a['y'] - b['y']), abs(a['x'] + a['w'] - b['x'] - b['w']), abs(a['y'] + a['h'] - b['y'] - b['h']))


def overlaps(places):
    """Pieces of text that stand on each other."""
    found, texts = [], [t for t in places['texts'] if t['text'].strip()]
    for i, a in enumerate(texts):
        for b in texts[i + 1:]:
            if min(a['x'] + a['w'], b['x'] + b['w']) - max(a['x'], b['x']) > 1 and min(a['y'] + a['h'], b['y'] + b['h']) - max(a['y'], b['y']) > 5:
                found.append((a['text'][:30], b['text'][:30]))
    return found


all_lines = all_good = 0
bad = 0
for path in sorted(glob.glob(os.path.join(out, 'ours', '*%s*.json' % part))):
    name = os.path.basename(path)[:-5]
    ours = json.load(open(path))
    ours['texts'] = [t for t in ours['texts'] if not t.get('mark')]
    if ours['simplified']:
        print(f'{name}: shown as plain text')
        continue
    go = json.load(open(os.path.join(out, 'go', name + '.json')))
    width = int(re.search(r'-(700|380)', name).group(1))
    said = []
    a, b = letters(ours), letters(go)
    text_a, text_b = ''.join(c for c, _ in a), ''.join(c for c, _ in b)
    good = total = 0
    if text_a != text_b:
        n = next((i for i, (x, y) in enumerate(zip(text_a, text_b)) if x != y), min(len(text_a), len(text_b)))
        said.append(f'TEXT differs at {n} of {len(text_b)}: ours {text_a[n:n+40]!r}, go {text_b[n:n+40]!r}')
    else:
        starts_a, starts_b = lines(ours), lines(go)
        total = len(starts_b)
        # A line is the same when it starts and ends at the same letters.
        order = sorted(starts_b) + [len(text_b)]
        ends = starts_a | {len(text_a)}
        for i, start in enumerate(order[:-1]):
            if start in starts_a and order[i + 1] in ends:
                good += 1
            elif verbose:
                said.append(f'line {text_b[start:order[i + 1]][:50]!r}')
        # Places and looks of the text.
        moved, wrong = [], []
        for (_, i), (_, j) in zip(a, b):
            t, g = ours['texts'][i], go['texts'][j]
            if not same_color(t['color'], g['color']):
                wrong.append((t['text'][:30], t['color'], g['color']))
            if t['weight'] != g['weight'] and (int(t['weight']) >= 600) != (int(g['weight']) >= 600) or t['italic'] != g['italic'] or abs(t['size'] - g['size']) > 0.1:
                wrong.append((t['text'][:30], t['weight'], t['italic'], t['size'], 'go', g['weight'], g['italic'], g['size']))
            if abs(middle(t) - middle(g)) > NEAR:
                moved.append((t['text'][:30], round(middle(t) - middle(g), 1)))
        # Pieces of text that start at the same letter start at the same place.
        first_a = {n: a[n][1] for n in range(len(a)) if n == 0 or a[n][1] != a[n - 1][1]}
        first_b = {n: b[n][1] for n in range(len(b)) if n == 0 or b[n][1] != b[n - 1][1]}
        aside = []
        for n in first_a.keys() & first_b.keys():
            t, g = ours['texts'][first_a[n]], go['texts'][first_b[n]]
            lead = lambda piece: (len(piece['text']) - len(piece['text'].lstrip())) * 3.8
            if abs(t['x'] + lead(t) - g['x'] - lead(g)) > NEAR:
                aside.append((t['text'][:30], round(t['x'] - g['x'], 1)))
        for what, items in (('TEXT LOOK', wrong), ('TEXT MOVED DOWN', moved), ('TEXT MOVED ASIDE', aside)):
            seen = list(dict.fromkeys(items))
            if seen:
                said.append(f'{what} {len(seen)}: {seen[:12 if verbose else 2]}')
    all_lines += total
    all_good += good
    if len(ours['pictures']) != len(go['pictures']):
        said.append(f"PICTURES {len(ours['pictures'])}, go {len(go['pictures'])}")
    else:
        for p, g in zip(ours['pictures'], go['pictures']):
            if distance(p, g) > NEAR:
                said.append(f"PICTURE {p['alt'][:20]!r} {[round(p[k], 1) for k in 'xywh']} go {[g[k] for k in 'xywh']}")
    # Each coloured box of Chromium has one of ours at the same place, with the same colours.
    missing = 0
    for g in go['boxes']:
        near = [b for b in ours['boxes'] if distance(b, g) <= NEAR]
        # Its borders are there too, as part of a box or as lines of their own.
        x, y, w, h = (g[k] for k in 'xywh')
        sides = [(x, y, w, 0), (x + w, y, 0, h), (x, y + h, w, 0), (x, y, 0, h)]
        for side, (thick, (sx, sy, sw, sh)) in enumerate(zip(g['borders'], sides)):
            if thick == 0 or max(sides[side][2:]) < 3:
                continue
            flat = {'x': sx, 'y': sy, 'w': sw, 'h': sh}
            here = any(b['border'] > 0 or b['background'] for b in near) and any(b['border'] > 0 for b in near)
            near_line = lambda b: distance(b, flat) <= thick + NEAR
            long_line = lambda b: (abs(b['y'] - sy) <= thick + 1 and b['h'] <= thick + 1 and b['x'] <= sx + 2 and b['x'] + b['w'] >= sx + sw - 2) if sh == 0 else (abs(b['x'] - sx) <= thick + 1 and b['w'] <= thick + 1 and b['y'] <= sy + 2 and b['y'] + b['h'] >= sy + sh - 2)
            colors = [b['borderColor'] for b in near if b['border'] > 0] + [b['background'] for b in ours['boxes'] if near_line(b) or long_line(b)]
            # Raised and sunk borders have shades that only the picture shows.
            if colors and g['borderColor'] and g['borderStyle'] not in ('inset', 'outset') and not any(same_color(c, g['borderColor']) for c in colors):
                missing += 1
                said.append(f"BORDER COLOR of {g['tag']} {[g[k] for k in 'xywh']} {g['borderColor']}, ours {colors[:3]}")
            if not here and not any(near_line(b) or long_line(b) for b in ours['boxes']):
                missing += 1
                said.append(f"BORDER {'top right bottom left'.split()[side]} of {g['tag']} {[g[k] for k in 'xywh']} {g['borderColor']}")
        if g['background'] and color(g['background'])[3] > 0:
            if not any(same_color(b['background'], g['background']) for b in near):
                missing += 1
                if missing <= (20 if verbose else 2):
                    closest = min(ours['boxes'], key=lambda b: distance(b, g), default=None)
                    said.append(f"BOX {g['tag']} {[g[k] for k in 'xywh']} {g['background']}; closest {closest and ([round(closest[k], 1) for k in 'xywh'], closest['background'])}")
    if missing:
        said.append(f"BOXES {missing} of {len(go['boxes'])} not there")
    past = [t['text'][:30] for t in ours['texts'] if t['x'] + t['w'] > width + 1 or t['x'] < -1]
    if past:
        said.append(f'PAST THE EDGE {past[:3]}')
    if text_on := overlaps(ours):
        if not overlaps(go):
            said.append(f'OVERLAP {text_on[:3]}')
    if abs(ours['height'] - go['height']) > NEAR:
        said.append(f"HEIGHT {ours['height']:.1f}, go {go['height']}")
    if said:
        bad += 1
    print(f'{name}: {good}/{total} lines' + ''.join('\n    ' + s for s in said))
print(f'{all_good} of {all_lines} lines break at the same word ({100 * all_good / max(all_lines, 1):.1f} of 100); {bad} pages with differences')
