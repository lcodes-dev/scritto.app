"""Puts a take on a backdrop, with captions, a drawn pointer and close-ups.

Usage: cut.py TAKE OUT.mp4, or cut.py TAKE --stills FOLDER SECONDS... to look at single frames first. TAKE is what take.py wrote.
The names of moments are the marks in scenes.py.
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
WINDOW_W, WINDOW_H, WINDOW_X, WINDOW_Y = 1520, 855, 200, 178
SHADOW_ROOM = 120
CREAM = 253, 246, 234
CLAY = 198, 106, 72
THEME_BACKDROPS = [(79, 122, 94), (62, 97, 166), (178, 78, 48), (120, 90, 178), (52, 42, 34)]
CAPTIONS = [  # moment, seconds after it, words
    ("overview", -0.33, "Everything that needs you today, in one place"), ("senders", 0.1, "New senders wait until you let them in"),
    ("mail", 0.1, "Turn a sentence into a to-do"), ("reply", 0.1, "Reply in place, with time to undo"),
    ("capture", 0.1, "Type it, and it's on your calendar"), ("work", 0.7, "GitHub, Linear and Todoist, next to your mail"),
    ("search", 0.1, "Search every email, even offline"), ("settings", 0.1, "Six themes to make it yours"),
]
WHOLE_WINDOW = 600, 337.5, 1
CAMERA = [  # moment, seconds after it, the middle in points, how close
    ("overview", 1.2, (470, 225, 1.32)), ("senders", 0.45, (710, 235, 1.3)), ("mail", 0, WHOLE_WINDOW), ("mail", 1.75, (738, 260, 1.3)),
    ("reply", 0.5, (710, 415, 1.3)), ("capture", -0.1, (600, 240, 1.35)), ("calendar", -0.1, WHOLE_WINDOW), ("calendar", 1.1, (900, 340, 1.2)),
    ("work", -0.1, WHOLE_WINDOW), ("work items", 0.55, (715, 270, 1.25)), ("search", 0, (600, 255, 1.35)), ("found", -1.25, (710, 281, 1.2)),
    ("settings", -0.1, WHOLE_WINDOW),
]
INTRO, OUTRO, CROSSFADE = int(1.9 * FPS), 3 * FPS, 16
HERE = pathlib.Path(__file__).resolve().parent
FONTS, ICON = HERE / "../../fonts", HERE / "../../../brand/icon-paper.png"

take = sys.argv[1]
recorded = json.loads(pathlib.Path(f"{take}.json").read_text())
marks, track, presses = recorded["marks"], recorded["track"], recorded["presses"]

# The way through the settings is left out: from the press on Settings to just before the first theme.
cut_from = next(n for n in presses if n >= marks["settings"]) + 3
cut_to = marks["themes"] - 14
last = marks["end"] - 1
# For each frame of the video, the frame of the take.
sources = [0] * INTRO + list(range(cut_from)) + list(range(cut_to, last)) + [last] * OUTRO
outro_from = len(sources) - OUTRO


def shown_at(n):
    """When the frame of the take shows in the video."""
    return INTRO + (n if n < cut_from else cut_from + max(0, n - cut_to))


def moment(name, seconds):
    return shown_at(marks[name]) + int(seconds * FPS)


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


def centred(lines, height):
    """Lines of (words, font, top) in cream."""
    picture = Image.new("RGBA", (OUT_W, height), CREAM + (0,))
    draw = ImageDraw.Draw(picture)
    for words, face, top in lines:
        draw.text((OUT_W / 2, top), words, font=face, fill=CREAM + (255,), anchor="ma")
    return picture


def title_card(icon_size, top, lines):
    card = centred([(words, face, top + icon_size + 6 + below) for words, face, below in lines], OUT_H)
    icon = Image.open(ICON).convert("RGBA").resize((icon_size, icon_size), Image.LANCZOS)
    card.paste(icon, ((OUT_W - icon_size) // 2, top), icon.getchannel("A"))
    return np.asarray(card)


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
BIG, MIDDLE, CAPTION, SMALL = font("Newsreader-SemiBold", 150), font("Newsreader-SemiBold", 50), font("Newsreader-SemiBold", 62), font("Geist-Medium", 34)
FIRST_CARD = title_card(190, 64, [("Scritto", BIG, 0), ("Mail, to-dos, calendar and notes in one calm app", MIDDLE, 196)])
LAST_CARD = title_card(230, 205, [("Scritto", BIG, 0), ("Mail, to-dos, calendar and notes, on your computer", MIDDLE, 200), ("scritto.app", SMALL, 288)])
captions = [(moment(name, after), np.asarray(centred([(words, CAPTION, 0)], 110))) for name, after, words in CAPTIONS]
caption_ends = [start for start, _ in captions[1:]] + [outro_from + 4]
camera_moves = [(moment(name, after), place) for name, after, place in CAMERA]
shown_presses = [(shown_at(n), track[n]) for n in presses if not cut_from <= n < cut_to]
theme_presses = [n for n in presses if n >= marks["themes"]]
backdrops = [(shown_at(n) + 4, color) for n, color in zip(theme_presses, THEME_BACKDROPS)] + [(outro_from, CLAY)]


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


def backdrop(i):
    color = np.array(CLAY, float)
    for start, following in backdrops:
        color = mixed(color, np.array(following, float), eased((i - start) / 22))
    return color.round()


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
    frame[:] = backdrop(i)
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

    for (start, words), end in zip(captions, caption_ends):
        if start <= i < end + 16:
            comes, goes = eased((i - start - 8) / 18), eased((i - end) / 12)
            lay(frame, words, 76 - 14 * comes - 10 * goes, min(comes, 1 - goes))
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
    read, picture, before_cut = 0, None, None
    for i, n in enumerate(sources):
        while read <= n:
            if read == cut_from:
                before_cut = picture
            picture = as_picture(decoder.stdout.read(TAKE_SIZE[0] * TAKE_SIZE[1] * 3))
            read += 1
        part = eased((n - cut_to + 1) / CROSSFADE)
        shown = picture if before_cut is None or part == 1 else cv2.addWeighted(before_cut, 1 - part, picture, part, 0)
        encoder.stdin.write(compose(i, shown).data)
    encoder.stdin.close()
    decoder.kill()
    sys.exit(encoder.wait())


if sys.argv[2] == "--stills":
    save_stills(sys.argv[3], sys.argv[4:])
else:
    save_video(sys.argv[2])
