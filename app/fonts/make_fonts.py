#!/usr/bin/env python3
"""Cuts the app's variable fonts into one file per weight, because Blood can't set a font's weight
(https://github.com/anomalyco/blood/issues/330). Geist has no italic, so its slanted files are made by leaning the
upright letters by 14 degrees, as the first version of the app did while drawing.

Three themes have their own letters, all under the Open Font License: Blood has OpenMono, and Anton with rough edges for
titles; Git has IBM Plex Sans, with IBM Plex Mono for what the app itself prints; Cutout has Figtree, with Bricolage
Grotesque for titles. They get the heights of Geist and Newsreader, so that a theme changes no layout. "Plex" is a
reserved name, which a changed copy can't have, so those files are called Git Sans and Git Mono.

    pip install fonttools && app/fonts/make_fonts.py
"""
import io
import math
import shutil
import urllib.request
from pathlib import Path

from fontTools import subset
from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

HERE = Path(__file__).resolve().parent
# Geist and Newsreader as variable fonts, from the branch of the first version of the app.
SOURCE = "https://raw.githubusercontent.com/lcodes-dev/scritto.app/5344bee/go/screens/fonts/"
LEAN = math.tan(math.radians(14))
WEIGHTS = {"Regular": 400, "Medium": 500, "SemiBold": 600, "Bold": 700}


def lean(font):
    glyphs = font["glyf"]
    for name in font.getGlyphOrder():
        glyph = glyphs[name]
        glyph.removeHinting()
        if glyph.isComposite():
            for part in glyph.components:
                if hasattr(part, "x"):
                    part.x = round(part.x + part.y * LEAN)
        elif glyph.numberOfContours > 0:
            for i, (x, y) in enumerate(glyph.coordinates):
                glyph.coordinates[i] = (round(x + y * LEAN), y)
    for name in font.getGlyphOrder():
        glyphs[name].recalcBounds(glyphs)
        width, _ = font["hmtx"][name]
        font["hmtx"][name] = (width, getattr(glyphs[name], "xMin", 0))
    font["post"].italicAngle = -14


def cut(family, style, places, leaning=False):
    font = instantiateVariableFont(TTFont(SOURCE / f"{family}.ttf", recalcTimestamp=False), places)
    if leaning:
        lean(font)
        style = "Italic" if style == "Regular" else style + "Italic"
    for number, text in {1: f"{family} {style}", 2: "Regular", 4: f"{family} {style}", 6: f"{family}-{style}", 16: family, 17: style}.items():
        font["name"].setName(text, number, 3, 1, 0x409)
    font["OS/2"].usWeightClass = int(places["wght"])
    font.save(HERE / f"{family}-{style}.ttf")


for style, weight in WEIGHTS.items():
    cut("Geist", style, {"wght": weight})
    cut("Geist", style, {"wght": weight}, leaning=True)
cut("Newsreader", "SemiBold", {"wght": 600, "opsz": 18})
for family in ("Geist", "Newsreader"):
    shutil.copy(SOURCE / f"{family}-OFL.txt", HERE)


OPEN_MONO = "https://raw.githubusercontent.com/anomalyco/openmono/6a91729ee0fcdd22894bac658db77145cf128401/"
GOOGLE = "https://raw.githubusercontent.com/google/fonts/d50d12f162efc7bde4ce60f64b03949c56c9f317/ofl/"
# How far a line of Geist, of Newsreader and of the system's Mono reaches above and below its baseline.
TEXT, TITLE, MONO = (1.005, 0.295), (0.735, 0.265), (0.928, 0.236)
CONDENSED = {"Regular": "", "Medium": "Medium", "SemiBold": "SemiBold", "Bold": "Bold"}


def fetched(address):
    with urllib.request.urlopen(address) as answer:
        return answer.read()


def with_letters_of(other, data):
    """The font in `data`, with only the letters that `other` has too."""
    font = TTFont(io.BytesIO(data), recalcTimestamp=False)
    options = subset.Options(layout_features=["ccmp", "locl", "mark", "mkmk"], hinting=False, name_IDs=["*"])
    cutter = subset.Subsetter(options)
    cutter.populate(unicodes=TTFont(HERE / f"{other}.ttf").getBestCmap())
    cutter.subset(font)
    return font


def set_heights(font, up, down):
    """How far a line reaches above and below its baseline, for each point of its size."""
    em = font["head"].unitsPerEm
    up, down = round(up * em), round(down * em)
    font["hhea"].ascent, font["hhea"].descent, font["hhea"].lineGap = up, -down, 0
    font["OS/2"].sTypoAscender, font["OS/2"].sTypoDescender, font["OS/2"].sTypoLineGap = up, -down, 0
    font["OS/2"].usWinAscent, font["OS/2"].usWinDescent = up, down


def tighten(font, part):
    """Puts the letters closer together, by a part of the size they are drawn at."""
    less = round(part * font["head"].unitsPerEm)
    for name, (width, left) in font["hmtx"].metrics.items():
        if width > 0 and name != "space":
            font["hmtx"][name] = (width - less, left)


def save_cut(name, other, data, places, heights, tighter=0.0, space=None, family=None):
    """One cut of the font in `data`, variable when `places` says where, with the letters of `other`. `space` is how wide
    a space is, as a part of the size, and `family` a name in place of the font's own."""
    font = with_letters_of(other, data)
    if places:
        font = instantiateVariableFont(font, places)
    set_heights(font, *heights)
    tighten(font, tighter)
    if space:
        font["hmtx"]["space"] = (round(space * font["head"].unitsPerEm), 0)
    if family:
        style = name.split("-")[1]
        for number in (16, 17, 21, 22, 25):
            font["name"].removeNames(nameID=number)
        for number, text in {1: f"{family} {style}", 2: "Regular", 3: name, 4: f"{family} {style}", 6: name}.items():
            font["name"].setName(text, number, 3, 1, 0x409)
    font.save(HERE / f"{name}.ttf")


def worn(place):
    """How far a stamp's edge is out at `place`: mostly not at all, and here and there a step in or out."""
    wave = math.sin(place * 0.0097) + math.sin(place * 0.0171 + 1.7) + math.sin(place * 0.0053 + 4.1)
    return 1 if wave > 1.7 else -1 if wave < -1.7 else 0


def roughen(font, step, drop):
    """Gives the letters the uneven edges of a stamp, `step` units deep, and puts them `drop` units lower."""
    letters = font.getGlyphSet()
    made = {}
    for name in font.getGlyphOrder():
        record = DecomposingRecordingPen(letters)
        letters[name].draw(record)
        pen, points = TTGlyphPen(None), []
        for what, places in record.value:
            if what == "moveTo":
                points = [places[0]]
            elif what == "lineTo":
                points += pieces([points[-1], places[0]])
            elif what == "qCurveTo":
                # Points between two others of the curve are implied.
                ends = [((a[0] + b[0]) / 2, (a[1] + b[1]) / 2) for a, b in zip(places[:-1], places[1:-1])] + [places[-1]]
                for by, end in zip(places[:-1], ends):
                    points += pieces([points[-1], by, end])
            else:
                if points[0] != points[-1]:
                    points += pieces([points[-1], points[0]])
                draw_worn(pen, points[1:], step, drop)
        made[name] = pen.glyph()
    for name, glyph in made.items():
        font["glyf"][name] = glyph
        font["hmtx"][name] = (font["hmtx"][name][0], getattr(glyph, "xMin", 0))


def pieces(curve):
    """The places along a line or a curve, about 30 units apart, without the first."""
    count = max(1, round(math.dist(curve[0], curve[-1]) / 30))
    while len(curve) < 3:
        curve = [curve[0], ((curve[0][0] + curve[-1][0]) / 2, (curve[0][1] + curve[-1][1]) / 2), curve[-1]]
    (ax, ay), (bx, by), (cx, cy) = curve
    at = [i / count for i in range(1, count + 1)]
    return [((1 - t) ** 2 * ax + 2 * t * (1 - t) * bx + t * t * cx, (1 - t) ** 2 * ay + 2 * t * (1 - t) * by + t * t * cy) for t in at]


def draw_worn(pen, points, step, drop):
    moved = []
    for i, (x, y) in enumerate(points):
        (ax, ay), (bx, by) = points[i - 1], points[(i + 1) % len(points)]
        long = math.hypot(bx - ax, by - ay) or 1
        out = step * worn(x * 1.3 + y)
        moved.append((round(x - (by - ay) / long * out), round(y + (bx - ax) / long * out - drop)))
    pen.moveTo(moved[0])
    for place in moved[1:]:
        pen.lineTo(place)
    pen.closePath()


for style, weight in CONDENSED.items():
    for slant in ("", "Italic"):
        name = (style + slant).replace("RegularItalic", "Italic")
        source = f"{OPEN_MONO}fonts/OpenMonoKinky/ttf/OpenMonoKinky-Condensed{weight}{slant}.ttf"
        font = with_letters_of("Geist-Regular", fetched(source))
        set_heights(font, *TEXT)
        font.save(HERE / f"OpenMono-{name}.ttf")
(HERE / "OpenMono-OFL.txt").write_bytes(fetched(OPEN_MONO + "OFL.txt"))

anton = with_letters_of("Newsreader-SemiBold", fetched(GOOGLE + "anton/Anton-Regular.ttf"))
roughen(anton, 24, 230)
# Its capitals are as high as the em, and are made lower than that.
anton["head"].unitsPerEm = 2360
set_heights(anton, *TITLE)
anton.save(HERE / "Anton-Stamped.ttf")
(HERE / "Anton-OFL.txt").write_bytes(fetched(GOOGLE + "anton/OFL.txt"))

for slant in ("", "-Italic"):
    plex = fetched(f"{GOOGLE}ibmplexsans/IBMPlexSans{slant}%5Bwdth,wght%5D.ttf")
    for style, weight in WEIGHTS.items():
        name = "GitSans-" + (style + slant[1:]).replace("RegularItalic", "Italic")
        save_cut(name, "Geist-Regular", plex, {"wght": weight, "wdth": 100}, TEXT, family="Git Sans")
plex_mono = {weight: fetched(f"{GOOGLE}ibmplexmono/IBMPlexMono-{weight}.ttf") for weight in ("Regular", "Medium", "SemiBold")}
save_cut("GitMono-Regular", "Geist-Regular", plex_mono["Regular"], None, MONO, family="Git Mono")
# Titles, menus and labels are tighter, and a space of a full letter would pull their words apart. The titles' capitals are
# in the middle of their line, as those of the labels beside them.
save_cut("GitMono-Label", "Geist-Regular", plex_mono["Medium"], None, MONO, 0.02, 0.42, "Git Mono")
save_cut("GitMono-Title", "Newsreader-SemiBold", plex_mono["SemiBold"], None, (0.85, 0.15), 0.045, 0.37, "Git Mono")
(HERE / "IBMPlex-OFL.txt").write_bytes(fetched(GOOGLE + "ibmplexsans/OFL.txt"))

for slant, file in {"": "Figtree", "Italic": "Figtree-Italic"}.items():
    figtree = fetched(f"{GOOGLE}figtree/{file}%5Bwght%5D.ttf")
    for style, weight in WEIGHTS.items():
        save_cut("Figtree-" + (style + slant).replace("RegularItalic", "Italic"), "Geist-Regular", figtree, {"wght": weight}, TEXT)
(HERE / "Figtree-OFL.txt").write_bytes(fetched(GOOGLE + "figtree/OFL.txt"))
bricolage = fetched(GOOGLE + "bricolagegrotesque/BricolageGrotesque%5Bopsz,wdth,wght%5D.ttf")
save_cut("BricolageGrotesque-Title", "Newsreader-SemiBold", bricolage, {"wght": 800, "opsz": 24, "wdth": 100}, TITLE, 0.03)
(HERE / "BricolageGrotesque-OFL.txt").write_bytes(fetched(GOOGLE + "bricolagegrotesque/OFL.txt"))
