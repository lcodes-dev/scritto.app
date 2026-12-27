"""Puts a take on a backdrop, with headings, a drawn pointer, close-ups and the measured time of each action.

Usage: cut.py TAKE OUT.mp4, or cut.py TAKE --stills FOLDER SECONDS... to look at single frames first. TAKE is what take.py wrote.
The names of moments are the marks in scenes.py. The times are those of times.json, which times.py writes.
"""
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
HEADINGS = [  # moment, heading, line under it. It shows from the first press after the moment, and the first one from the start.
    ("start", "Overview", "Mail, to-dos, GitHub, Jira and calendar together"),
    ("github", "Pull requests", "What changes, attached files, checks, comments and reviews"),
    ("issue", "GitHub issues", "Steps, attached files, code and comments"),
    ("jira", "Jira issues", "Tables, attached files and comments"),
    ("thread", "Threads", "HTML email with its files, and the to-dos, events and notes tied to it"),
    ("note", "Notes", "Tied to the call and the email"),
    ("todos", "To-dos", "With a reminder, notes, steps and the email it came from"),
]
FOOTNOTE = "App time per action: input, database and layout, measured at full speed. Drawing isn't counted. GitHub and Jira are local test servers."
WHOLE_WINDOW = 600, 337.5, 1
CAMERA = [  # an action, seconds after it, the middle in points, how close
    ("Open a pull request", 0.25, (660, 350, 1.25)), ("Open the linked note", 0.9, WHOLE_WINDOW), ("Open a to-do", 0.25, (660, 405, 1.25)),
]
FIRST_LINE = "Written in Blood, with Blood's own interface library"
LAST_LINES = [("{slowest} ms", "slowest action here, drawing not counted"), ("0.21 s", "from start to the first frame")]  # number, what it is
INTRO, LAST_STAYS, CROSSFADE, CAMERA_TIME, SECONDS = 90, 40, 14, 70, 35
HERE = pathlib.Path(__file__).resolve().parent
FONTS = HERE / "../../fonts"

take = sys.argv[1]
recorded = json.loads(pathlib.Path(f"{take}.json").read_text())
marks, track, presses = recorded["marks"], recorded["track"], recorded["presses"]
times_measured = json.loads((HERE / "times.json").read_text())

acted_at = dict(recorded["actions"])


def mixed(a, b, part):
    return a + (b - a) * part


def eased(part):
    u = min(1, max(0, part))
    return u**3 * (10 - 15 * u + 6 * u * u)


# For each frame of the video, the frame of the take.
sources = [0] * INTRO + list(range(marks["end"])) + [marks["end"] - 1] * LAST_STAYS
outro_from = len(sources)
sources += [marks["end"] - 1] * (SECONDS * FPS - outro_from)
# Escape goes back to the overview just before these. The page before it fades out.
left_at = [marks[name] - 2 for name in ("issue", "jira", "thread")]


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
    return np.asarray(written(120, [(f"{times_measured[name]} ms", NUMBER, RED, right, 0, "ra"), (name, SMALL, GREY, right, 54, "ra")]))


def first_card():
    return np.asarray(written(OUT_H, [("SCRITTO", BIG, CREAM, OUT_W / 2, 250, "ma"), (FIRST_LINE, MIDDLE, GREY, OUT_W / 2, 440, "ma")]))


def last_card():
    words = []
    for i, (number, meaning) in enumerate(LAST_LINES):
        words += [(number.format(slowest=max(times_measured.values())), BIG_NUMBER, RED, 760, 500 + 130 * i, "rs"), (meaning, MIDDLE, CREAM, 810, 500 + 130 * i, "ls")]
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
FOOTER = np.asarray(written(40, [(FOOTNOTE, TINY, GREY, OUT_W / 2, 0, "ma")]))
headings = []
for name, heading, line in HEADINGS:
    since = INTRO - 20 if name == "start" else INTRO + min(n for n in acted_at.values() if n >= marks[name])
    headings.append((since, heading_picture(heading, line)))
# An action's time shows from its press until the next one's.
actions = [(INTRO + n, action_picture(name)) for name, n in recorded["actions"]]
camera_moves = [(INTRO + acted_at[name] + int(after * FPS), place) for name, after, place in CAMERA]
shown_presses = [(INTRO + n, track[n]) for n in presses]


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
        place = mixed(place, np.array(following, float), eased((i - start) / CAMERA_TIME))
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
    read, picture, page_left = 0, None, None
    for i, n in enumerate(sources):
        while read <= n:
            picture = as_picture(decoder.stdout.read(TAKE_SIZE[0] * TAKE_SIZE[1] * 3))
            read += 1
        since_left = min((n - at for at in left_at if n >= at), default=CROSSFADE)
        if since_left == 0:
            page_left = picture
        part = eased(since_left / CROSSFADE)
        shown = picture if part == 1 else cv2.addWeighted(page_left, 1 - part, picture, part, 0)
        encoder.stdin.write(compose(i, shown).data)
    encoder.stdin.close()
    decoder.kill()
    sys.exit(encoder.wait())


if sys.argv[2] == "--stills":
    save_stills(sys.argv[3], sys.argv[4:])
else:
    save_video(sys.argv[2])
