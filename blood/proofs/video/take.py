"""Drives Scritto with the mouse and the keys of the X test extension, and films it.

Usage: take.py TAKE SLOW [LOG]. Writes TAKE.mp4, and TAKE.json with where the pointer was. The app's clock runs SLOW times slower
than real time, so that a computer without a GPU still draws every frame of a 60 fps video. With SLOW 1 it rehearses, at 8 fps.
With LOG, where the build of measure.patch writes its times, nothing is filmed: it plays at full speed, and names each action there.
Places are in points of the window. Times are in seconds of the video.
"""
import json
import math
import pathlib
import random
import subprocess
import sys
import time

import numpy as np
from Xlib import XK, X, display
from Xlib.ext import xtest

TAKE, SLOW = sys.argv[1], float(sys.argv[2])
log = open(sys.argv[3], "a") if len(sys.argv) > 3 else None
WIDTH, HEIGHT, PIXELS_PER_POINT = 2400, 1350, 2
FPS = 60 if SLOW > 1 or log else 8

screen = display.Display()
root = screen.screen().root
encoder = None if log else subprocess.Popen(
    ["ffmpeg", "-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgr0", "-s", f"{WIDTH}x{HEIGHT}", "-r", str(FPS), "-i", "-",
     "-c:v", "libx264", "-preset", "ultrafast", "-qp", "8", "-pix_fmt", "yuv444p", f"{TAKE}.mp4"], stdin=subprocess.PIPE)
pointer = [760.0, 420.0]
track, presses, marks, actions = [], [], [], []
typing = random.Random(4)
finished = None


def is_half_drawn(picture):
    """Whether a part is still the plain light grey from before drawing. Scritto's own colours are never plain grey there."""
    dots = np.frombuffer(picture, np.uint8).reshape(HEIGHT, WIDTH, 4)[::16, ::16, :3]
    greys = dots[(dots[..., 0] == dots[..., 1]) & (dots[..., 1] == dots[..., 2])][:, 0]
    light = np.bincount(greys, minlength=256)[200:246]
    return light.max() > 0.003 * dots[..., 0].size


def grab():
    """The screen, or the last finished frame when it stays half drawn."""
    global finished
    for _ in range(12):
        picture = root.get_image(0, 0, WIDTH, HEIGHT, X.ZPixmap, 0xFFFFFFFF).data
        if not is_half_drawn(picture):
            finished = picture
            break
        time.sleep(0.012)
    return finished or picture


def film_frame():
    time.sleep(max(0, started + len(track) * SLOW / FPS - time.time()))
    if encoder:
        encoder.stdin.write(grab())
    track.append((round(pointer[0], 2), round(pointer[1], 2)))


def wait(seconds):
    for _ in range(round(seconds * FPS)):
        film_frame()


def place_pointer():
    xtest.fake_input(screen, X.MotionNotify, x=round(pointer[0] * PIXELS_PER_POINT), y=round(pointer[1] * PIXELS_PER_POINT))
    screen.flush()


def move(x, y, seconds=0.7, after=0.12):
    """Along a slight curve, slow at both ends."""
    from_x, from_y = pointer
    length = math.hypot(x - from_x, y - from_y) or 1
    frames = max(2, round(seconds * FPS))
    for i in range(1, frames + 1):
        u = i / frames
        part = u**3 * (10 - 15 * u + 6 * u * u)
        bend = min(24, length * 0.06) * math.sin(math.pi * part) / length
        pointer[0] = from_x + (x - from_x) * part - (y - from_y) * bend
        pointer[1] = from_y + (y - from_y) * part + (x - from_x) * bend
        place_pointer()
        film_frame()
    wait(after)


def button(number, is_down):
    xtest.fake_input(screen, X.ButtonPress if is_down else X.ButtonRelease, number)
    screen.flush()


def act(name):
    """Names what the next press or key does, for the times on the screen."""
    actions.append((name, len(track)))
    if log:
        print("ACTION", name, file=log, flush=True)


def click(x, y, seconds=0.7, after=0.5, does=""):
    move(x, y, seconds)
    if does:
        act(does)
    presses.append(len(track))
    button(1, True)
    wait(0.07)
    button(1, False)
    wait(after)


def drag(x, y, to_x, seconds=1.0):
    move(x, y)
    presses.append(len(track))
    button(1, True)
    wait(0.12)
    move(to_x, y, seconds, after=0.1)
    button(1, False)
    wait(0.25)


def wheel(clicks, gap=0.05):
    """Down, or up when it is less than none."""
    number = 5 if clicks > 0 else 4
    for _ in range(abs(clicks)):
        button(number, True)
        button(number, False)
        wait(gap)


def send_key(symbol, is_down):
    xtest.fake_input(screen, X.KeyPress if is_down else X.KeyRelease, screen.keysym_to_keycode(symbol))


def key(name, with_control=False, after=0.3):
    symbols = ([XK.XK_Control_L] if with_control else []) + [XK.string_to_keysym(name)]
    for symbol in symbols:
        send_key(symbol, True)
    screen.flush()
    film_frame()
    for symbol in reversed(symbols):
        send_key(symbol, False)
    screen.flush()
    wait(after)


def write(text, letters_per_second=17):
    names = {" ": "space", ",": "comma", ".": "period", "'": "apostrophe", "!": "exclam", "\n": "Return", ":": "colon"}
    due = 0
    for letter in text:
        symbol = XK.string_to_keysym(names.get(letter, letter))
        needs_shift = screen.keycode_to_keysym(screen.keysym_to_keycode(symbol), 0) != symbol
        if needs_shift:
            send_key(XK.XK_Shift_L, True)
        send_key(symbol, True)
        send_key(symbol, False)
        if needs_shift:
            send_key(XK.XK_Shift_L, False)
        screen.flush()
        due += FPS / letters_per_second * typing.uniform(0.6, 1.4) * (1.6 if letter in " ,." else 1)
        while due >= 1:
            film_frame()
            due -= 1


def mark(name):
    """Names this moment, for the captions and the camera of cut.py."""
    marks.append((name, len(track)))
    print(name, len(track), flush=True)


place_pointer()
time.sleep(0.5 * SLOW)
started = time.time()
exec(pathlib.Path(__file__).with_name("scenes.py").read_text())
mark("end")
wait(0.5)
if encoder:
    encoder.stdin.close()
    encoder.wait()
pathlib.Path(f"{TAKE}.json").write_text(json.dumps({"track": track, "presses": presses, "marks": dict(marks), "actions": actions}))
