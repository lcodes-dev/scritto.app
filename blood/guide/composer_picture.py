#!/usr/bin/env python3
"""Puts the picture of a composer window in front of the picture of the inbox, as both are on a screen.

    composer_picture.py INBOX.png COMPOSER.png OUT.webp
"""
import sys
from PIL import Image, ImageDraw, ImageFilter

inbox, composer = (Image.open(name).convert("RGB") for name in sys.argv[1:3])
left, top = 960, 240  # Twice the points of content/screens.mjs.


def shape(size, box, radius, strength=255):
    mask = Image.new("L", size, 0)
    ImageDraw.Draw(mask).rounded_rectangle(box, radius, fill=strength)
    return mask


right, bottom = left + composer.width, top + composer.height
small = (inbox.width // 4, inbox.height // 4)
shadow = shape(small, (left // 4, top // 4 + 6, right // 4, bottom // 4 + 6), 6, 110)
inbox.paste((0, 0, 0), mask=shadow.filter(ImageFilter.GaussianBlur(12)).resize(inbox.size))
inbox.paste((128, 122, 113), mask=shape(inbox.size, (left - 2, top - 2, right + 1, bottom + 1), 26))
inbox.paste(composer, (left, top), shape(composer.size, (0, 0, composer.width - 1, composer.height - 1), 24))
inbox.save(sys.argv[3], quality=80)
