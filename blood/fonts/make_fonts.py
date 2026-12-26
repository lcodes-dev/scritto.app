#!/usr/bin/env python3
"""Cuts the app's variable fonts into one file per weight, because Blood can't set a font's weight
(https://github.com/anomalyco/blood/issues/330). Geist has no italic, so its slanted files are made by leaning the
upright letters by 14 degrees, which is what the Go app does while drawing.

    pip install fonttools && blood/fonts/make_fonts.py
"""
import math
import shutil
from pathlib import Path

from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

HERE = Path(__file__).resolve().parent
SOURCE = HERE.parents[1] / "go/screens/fonts"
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
