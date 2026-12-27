"""Puts a take on a backdrop, with headings, a drawn pointer, close-ups and the measured time of each action.

Usage: cut.py [--short] TAKE OUT.mp4, or cut.py [--short] TAKE --stills FOLDER SECONDS... to look at single frames first. TAKE is what
take.py wrote. --short makes the video of 25 seconds.
The names of moments are the marks in scenes.py. The times are those of times.json, which times.py writes.
"""
import bisect
import json
import pathlib
import subprocess
import sys

import cv2
import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

FPS = 60
TAKE_SIZE = 2400, 1350  # 2 pixels for each point
POINTS = 1200, 675
OUT_W, OUT_H = 1920, 1080
WINDOW_W, WINDOW_H, WINDOW_X, WINDOW_Y = 1520, 855, 200, 138
SHADOW_ROOM = 120
CREAM, GREY, RED = (247, 241, 231), (168, 158, 147), (236, 60, 82)
BACKDROP = 36, 31, 30
HEADINGS = [  # moment, heading, line under it. It shows from the first action after the moment.
    ("overview", "Overview", "Mail, to-dos, GitHub, Jira and calendar, read from SQLite"),
    ("github", "GitHub", "Review, comment and merge a pull request"),
    ("jira", "Jira", "Read an issue and complete it"),
    ("thread", "Threads", "Each email keeps its issues, to-dos, events and notes"),
    ("note", "Notes", "Linked back to the email and the call"),
    ("todos", "To-dos", "Yours and those from GitHub and Jira, in one list"),
    ("search", "Search", "Full text, on this computer"),
    ("settings", "Themes", "All eight"),
]
FOOTNOTE = "App time per action: input, database and layout, measured at full speed. Drawing, here on a processor without a GPU, isn't counted. GitHub and Jira are local test servers."
WHOLE_WINDOW = 600, 337.5, 1
CAMERA = [  # moment or action, seconds after it, the middle in points, how close
    ("github", 0.9, (715, 300, 1.2)), ("github", 2.2, (715, 394, 1.2)), ("github", 5.9, WHOLE_WINDOW), ("jira", 0.8, (715, 250, 1.2)), ("jira", 2.4, WHOLE_WINDOW),
    ("thread", 1.0, (720, 230, 1.3)), ("note", 0.75, (710, 400, 1.2)), ("todos", -0.1, WHOLE_WINDOW), ("search", 0, (600, 300, 1.2)), ("found", -1.25, WHOLE_WINDOW),
]
FIRST_LINES = ["Written in Blood, with Blood's own interface library", "20,000 emails in SQLite  ·  4 processor cores  ·  no GPU"]
LAST_LINES = [  # number, what it is
    ("{Scroll the overview} ms", "slowest step while scrolling the overview"), ("{slowest} ms", "slowest action in this video"),
    ("0.27 s", "from start to the first frame, 20,000 emails"), ("12 MB", "program, one file without its fonts"),
]
SMALL_PRINT = [
    "App time: input, database and layout. Drawing isn't counted, since this computer draws without a GPU.",
    "Release build on Linux, 4 cores of an Intel Xeon at 2.6 GHz. Made-up mail, local test servers for GitHub and Jira.",
    "Filmed with a slowed clock to catch every frame, played at normal speed. Blood 0.0.24.",
]
SHORT_SECONDS = 25
SHORT_PARTS = [  # an action, the first and last frame kept, counted from it, and for how many frames the last one stays
    ("Scroll the overview", -10, 60, 0), ("Open a pull request", -8, 63, 60),
    ("Merge the pull request", -90, -6, 40), ("Merge the pull request", -6, 80, 0),
    ("Open a Jira issue", -8, 90, 25), ("Open a Jira issue", 90, 205, 0),
    ("Open the conversation", -8, 373, 25), ("Search 20,000 emails", -8, 100, 40),
]
SHORT_CAMERA = [
    ("Open a pull request", 0.2, (720, 230, 1.25)), ("Merge the pull request", -1.9, (1000, 170, 1.5)), ("Merge the pull request", 0.2, WHOLE_WINDOW),
    ("Open a Jira issue", 0.2, (739, 220, 1.3)), ("Complete it in Jira", 0.2, WHOLE_WINDOW),
    ("Open the conversation", 0.2, (715, 225, 1.3)), ("Tick off a to-do", -0.8, (740, 190, 1.7)), ("Open the linked note", 0.2, (700, 330, 1.15)),
    ("Search 20,000 emails", -0.1, (600, 300, 1.2)),
]
SHORT_LAST_LINES = [
    ("{Scroll the overview} ms", "slowest scrolling step, drawing not counted"), ("{slowest} ms", "slowest action here, drawing not counted"),
    ("0.27 s", "from start to the first frame"),
]
SHORT_FOOTNOTE = "App time per action: input, database and layout, measured at full speed. Drawing isn't counted. GitHub and Jira are local test servers."
HERE = pathlib.Path(__file__).resolve().parent
FONTS = HERE / "../../fonts"

arguments = [text for text in sys.argv[1:] if text != "--short"]
is_short = len(arguments) < len(sys.argv) - 1
INTRO, CROSSFADE = 100 if is_short else int(1.9 * FPS), 16
take = arguments[0]
recorded = json.loads(pathlib.Path(f"{take}.json").read_text())
marks, track, presses = recorded["marks"], recorded["track"], recorded["presses"]
times_measured = json.loads((HERE / "times.json").read_text())

acted_at = dict(recorded["actions"])
if is_short:
    kept = [(acted_at[name] + start, acted_at[name] + end, held) for name, start, end, held in SHORT_PARTS]
else:
    # The way through the settings is left out: from the press on Settings to just before the first theme.
    kept = [(0, next(n for n in presses if n >= marks["settings"]) + 3, 0), (marks["themes"] - 14, marks["end"] - 1, 0)]
# For each frame of the video, the frame of the take.
sources = [kept[0][0]] * INTRO + [n for start, end, held in kept for n in [*range(start, end), *[end - 1] * held]]
outro_from = len(sources)
sources += [kept[-1][1]] * (SHORT_SECONDS * FPS - outro_from if is_short else int(4.5 * FPS))


def is_kept(n):
    return any(start <= n < end for start, end, _ in kept)


def shown_at(n):
    """When the frame of the take shows in the video, or the first one after it that does."""
    return bisect.bisect_left(sources, n, INTRO)


def moment(name, seconds):
    return shown_at((marks | acted_at)[name]) + int(seconds * FPS)


def mixed(a, b, part):
    return a + (b - a) * part


def eased(part):
    u = min(1, max(0, part))
    return u**3 * (10 - 15 * u + 6 * u * u)


def times(a, b):
    """The product of two pictures whose 255 means 1."""
    return cv2.multiply(a, b, scale=1 / 255)


def three(channel):
    return cv2.merge([channel] * 3)


# What is drawn once.

def font(name, size):
    return ImageFont.truetype(str(FONTS / f"{name}.ttf"), size)


def written(height, words):
    """A picture as wide as the video with (words, font, color, x, top, anchor)."""
    picture = Image.new("RGBA", (OUT_W, height), CREAM + (0,))
    draw = ImageDraw.Draw(picture)
    for text, face, color, x, top, anchor in words:
        draw.text((x, top), text, font=face, fill=color + (255,), anchor=anchor)
    return picture


def heading_picture(heading, line):
    return np.asarray(written(120, [(heading.upper(), HEADING, CREAM, WINDOW_X, 0, "la"), (line, SMALL, GREY, WINDOW_X, 54, "la")]))


def action_picture(name):
    right = WINDOW_X + WINDOW_W
    words = name.replace("20,000 emails", "all mail") if is_short else name
    return np.asarray(written(120, [(f"{times_measured[name]} ms", NUMBER, RED, right, 0, "ra"), (words, SMALL, GREY, right, 54, "ra")]))


def first_card():
    middle = OUT_W / 2
    card = written(OUT_H, [("SCRITTO", BIG, CREAM, middle, 250, "ma")] + [(line, MIDDLE, GREY, middle, 440 + 54 * i, "ma") for i, line in enumerate(FIRST_LINES[:1] if is_short else FIRST_LINES)])
    return np.asarray(card)


def last_card():
    numbers = {**times_measured, "slowest": max(times_measured[name] for name, n in acted_at.items() if is_kept(n))}
    lines, small_print, top = (SHORT_LAST_LINES, [], 436) if is_short else (LAST_LINES, SMALL_PRINT, 210)
    words = [(line, SMALL, GREY, OUT_W / 2, 770 + 42 * i, "ma") for i, line in enumerate(small_print)]
    for i, (number, meaning) in enumerate(lines):
        words += [(number.format_map(numbers), BIG_NUMBER, RED, 760, top + 130 * i, "rs"), (meaning, MIDDLE, CREAM, 810, top + 130 * i, "ls")]
    return np.asarray(written(OUT_H, words))


def window_shape():
    big = Image.new("L", (WINDOW_W * 2, WINDOW_H * 2), 0)
    ImageDraw.Draw(big).rounded_rectangle((0, 0, WINDOW_W * 2 - 1, WINDOW_H * 2 - 1), 40, fill=255)
    return np.asarray(big.resize((WINDOW_W, WINDOW_H), Image.LANCZOS))


def window_shadow():
    room, size = SHADOW_ROOM, (WINDOW_W + 2 * SHADOW_ROOM, WINDOW_H + 2 * SHADOW_ROOM)
    small = Image.new("L", (size[0] // 4, size[1] // 4), 0)
    ImageDraw.Draw(small).rounded_rectangle((room // 4, room // 4 + 6, (WINDOW_W + room) // 4, (WINDOW_H + room) // 4 + 6), 6, fill=105)
    return 255 - np.asarray(small.filter(ImageFilter.GaussianBlur(9)).resize(size, Image.BICUBIC))


def pointer_picture():
    """Large, with its tip at 20, 20 and its colours multiplied by how opaque they are."""
    outline = [(x + 20, y + 20) for x, y in [(0, 0), (0, 150), (35, 118), (58, 172), (84, 161), (61, 108), (108, 108)]]
    picture = Image.new("RGBA", (200, 260), (0, 0, 0, 0))
    ImageDraw.Draw(picture).polygon([(x + 3, y + 8) for x, y in outline], fill=(0, 0, 0, 110))
    picture = picture.filter(ImageFilter.GaussianBlur(7))
    draw = ImageDraw.Draw(picture)
    draw.polygon(outline, fill=(24, 20, 17, 255))
    draw.line(outline + outline[:2], fill=(255, 255, 255, 255), width=11, joint="curve")
    pixels = np.asarray(picture).copy()
    pixels[..., :3] = times(pixels[..., :3], three(pixels[..., 3]))
    return pixels


SHAPE, SHADOW, POINTER = window_shape(), window_shadow(), pointer_picture()
BIG, HEADING, NUMBER, BIG_NUMBER = font("Anton-Stamped", 170), font("Anton-Stamped", 44), font("OpenMono-Bold", 42), font("OpenMono-Bold", 72)
MIDDLE, SMALL, TINY = font("OpenMono-Regular", 32), font("OpenMono-Regular", 23), font("Geist-Regular", 20)
FIRST_CARD, LAST_CARD = first_card(), last_card()
FOOTER = np.asarray(written(40, [(SHORT_FOOTNOTE if is_short else FOOTNOTE, TINY, GREY, OUT_W / 2, 0, "ma")]))
done_at = sorted(n for n in presses + list(acted_at.values()) if is_kept(n))
headings = []
for (name, heading, line), following in zip(HEADINGS, [marks[name] for name, _, _ in HEADINGS[1:]] + [marks["end"]]):
    done = [n for n in done_at if marks[name] <= n < following]
    if done:
        headings.append((moment(name, -0.33) if name == "overview" else shown_at(done[0]), heading_picture(heading, line)))
# An action's time shows from its press until the next one's.
actions = [(shown_at(n), action_picture(name)) for name, n in recorded["actions"] if is_kept(n)]
camera_moves = [(moment(name, after), place) for name, after, place in (SHORT_CAMERA if is_short else CAMERA)]
shown_presses = [(shown_at(n), track[n]) for n in presses if is_kept(n)]


# What is drawn for each frame.

def lay(frame, picture, y, strength):
    """Puts a picture as wide as the video on the frame."""
    y = round(y)
    top, bottom = max(0, y), min(OUT_H, y + len(picture))
    if strength <= 0 or bottom <= top:
        return
    part, under = picture[top - y:bottom - y], frame[top:bottom]
    opacity = three(cv2.convertScaleAbs(part[..., 3], alpha=strength))
    under[:] = cv2.add(times(part[..., :3].copy(), opacity), times(under, 255 - opacity))


def camera(i):
    place = np.array(WHOLE_WINDOW, float)
    for start, following in camera_moves:
        place = mixed(place, np.array(following, float), eased((i - start) / 50))
    x, y, close = place
    half_w, half_h = POINTS[0] / 2 / close, POINTS[1] / 2 / close
    return min(POINTS[0] - half_w, max(half_w, x)), min(POINTS[1] - half_h, max(half_h, y)), close


def draw_press(window, x, y, age):
    ring = window.copy()
    cv2.circle(ring, (int(x * 16), int(y * 16)), int((10 + 26 * eased(age / 2 + 0.5)) * 16), (214, 120, 84), 3, cv2.LINE_AA, 4)
    return cv2.addWeighted(ring, 0.85 * (1 - age), window, 1 - 0.85 * (1 - age), 0)


def draw_pointer(window, x, y, size):
    left, top = int(x) - 12, int(y) - 12
    right, bottom = min(WINDOW_W, left + 90), min(WINDOW_H, top + 100)
    from_x, from_y = max(0, left), max(0, top)
    if right <= from_x or bottom <= from_y:
        return
    placed = np.float32([[size, 0, x - 20 * size - left], [0, size, y - 20 * size - top]])
    part = cv2.warpAffine(POINTER, placed, (90, 100), flags=cv2.INTER_AREA)[from_y - top:bottom - top, from_x - left:right - left]
    under = window[from_y:bottom, from_x:right]
    under[:] = cv2.add(part[..., :3].copy(), times(under, 255 - three(part[..., 3])))


def draw_window(i, picture):
    """The window's content as the camera sees it, with the presses and the pointer."""
    middle_x, middle_y, close = camera(i)
    scale = WINDOW_W / POINTS[0] * close

    def place(point):
        return (point[0] - middle_x) * scale + WINDOW_W / 2, (point[1] - middle_y) * scale + WINDOW_H / 2

    left, top = place((0, 0))
    if scale / 2 < 0.72:
        picture = cv2.GaussianBlur(picture, (0, 0), 0.55)  # It gets smaller, and thin lines would flicker.
    window = cv2.warpAffine(picture, np.float32([[scale / 2, 0, left], [0, scale / 2, top]]), (WINDOW_W, WINDOW_H), flags=cv2.INTER_CUBIC, borderMode=cv2.BORDER_REPLICATE)
    for start, point in shown_presses:
        if 0 <= i - start < 26:
            window = draw_press(window, *place(point), (i - start) / 26)
    if INTRO - 10 < i < outro_from + 30:
        pressed = max([0] + [1 - abs(i - start - 3) / 7 for start, _ in shown_presses])
        draw_pointer(window, *place(track[sources[i]]), 0.3 * (1 - 0.12 * pressed) * (1 + 0.25 * (close - 1)))
    return window


def compose(i, picture):
    frame = np.empty((OUT_H, OUT_W, 3), np.uint8)
    frame[:] = BACKDROP
    since_intro, since_outro = i - INTRO + 50, i - outro_from
    lay(frame, FIRST_CARD, -60 * eased(since_intro / 40), 1 - eased(since_intro / 28))
    lay(frame, LAST_CARD, 40 * (1 - eased((since_outro - 34) / 45)), eased((since_outro - 34) / 40))

    top = round(mixed(600, WINDOW_Y, eased(since_intro / 62)) + eased((since_outro - 6) / 60) * (OUT_H + 60 - WINDOW_Y))
    start, end = max(0, top - SHADOW_ROOM), min(OUT_H, top + WINDOW_H + SHADOW_ROOM)
    if end > start:
        under = frame[start:end, WINDOW_X - SHADOW_ROOM:WINDOW_X + WINDOW_W + SHADOW_ROOM]
        under[:] = times(under, three(SHADOW[start - top + SHADOW_ROOM:end - top + SHADOW_ROOM]))
    seen = min(OUT_H, top + WINDOW_H) - top
    if seen > 0:
        shape, under = three(SHAPE[:seen]), frame[top:top + seen, WINDOW_X:WINDOW_X + WINDOW_W]
        under[:] = cv2.add(times(draw_window(i, picture)[:seen], shape), times(under, 255 - shape))

    lay(frame, FOOTER, 1022, eased(since_intro / 62) - eased(since_outro / 20))
    for pictures in headings, actions:
        for (start, words), end in zip(pictures, [start for start, _ in pictures[1:]] + [outro_from]):
            lay(frame, words, 34, min(eased((i - start - 5) / 6), 1 - eased((i - end) / 5)))
    return frame


# Reading and writing.

RAW = ["-f", "rawvideo", "-pix_fmt", "rgb24"]


def as_picture(data):
    return np.frombuffer(data, np.uint8).reshape(TAKE_SIZE[1], TAKE_SIZE[0], 3)


def save_stills(folder, seconds):
    pathlib.Path(folder).mkdir(parents=True, exist_ok=True)
    for text in seconds:
        i = min(len(sources) - 1, int(float(text) * FPS))
        at = max(0, sources[i] / FPS - 0.001)
        data = subprocess.run(["ffmpeg", "-v", "error", "-ss", str(at), "-i", f"{take}.mp4", "-frames:v", "1", *RAW, "-"], capture_output=True, check=True).stdout
        Image.fromarray(compose(i, as_picture(data))).save(f"{folder}/{text}.png")


def save_video(path):
    decoder = subprocess.Popen(["ffmpeg", "-v", "error", "-i", f"{take}.mp4", *RAW, "-"], stdout=subprocess.PIPE)
    encoder = subprocess.Popen(
        ["ffmpeg", "-v", "error", "-y", *RAW, "-s", f"{OUT_W}x{OUT_H}", "-r", str(FPS), "-i", "-", "-vf", "scale=out_color_matrix=bt709:out_range=tv",
         "-c:v", "libx264", "-crf", "16", "-profile:v", "high", "-pix_fmt", "yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
         "-movflags", "+faststart", path], stdin=subprocess.PIPE)
    read, picture, before_cut, cut_at = 0, None, None, 0
    for i, n in enumerate(sources):
        if i and n > sources[i - 1] + 1:
            before_cut, cut_at = picture, i
        while read <= n:
            picture = as_picture(decoder.stdout.read(TAKE_SIZE[0] * TAKE_SIZE[1] * 3))
            read += 1
        part = eased((i - cut_at + 1) / CROSSFADE)
        shown = picture if before_cut is None or part == 1 else cv2.addWeighted(before_cut, 1 - part, picture, part, 0)
        encoder.stdin.write(compose(i, shown).data)
    encoder.stdin.close()
    decoder.kill()
    sys.exit(encoder.wait())


if arguments[1] == "--stills":
    save_stills(arguments[2], arguments[3:])
else:
    save_video(arguments[1])
