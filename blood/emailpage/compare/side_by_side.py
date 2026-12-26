#!/usr/bin/env python3
"""Puts our picture of each sample beside Chromium's. Run run.sh and ours.sh first.
   side_by_side.py OUT_FOLDER"""
import glob, os, sys
from PIL import Image, ImageDraw, ImageFont

out = sys.argv[1]
results = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'results')
os.makedirs(results, exist_ok=True)
bold = ImageFont.truetype('/usr/share/fonts/opentype/inter/Inter-Bold.otf', 20)
plain = ImageFont.truetype('/usr/share/fonts/opentype/inter/Inter-Regular.otf', 17)
titles = {
    '01': 'A short personal email', '02': 'Gmail reply, quote open', '03': 'Outlook reply, quote open', '04': 'Plain text',
    '05': 'Newsletter of nested tables', '06': 'Newsletter with @media', '07': 'Receipt', '08': 'Invitation',
    '09': 'Notification with a button', '10': 'Long Italian thread, quotes open', '11': 'Broken HTML',
}
for number, title in titles.items():
    start = f'{out}/go/{number}-*-light-700'
    base = os.path.basename((glob.glob(start + '-open.png') or glob.glob(start + '.png'))[0])
    shown = []
    for look, width in (('light', 700), ('dark', 380)):
        name = base.replace('light-700', f'{look}-{width}')
        for side, label in (('ours', 'Ours'), ('go', 'Go page')):
            image = Image.open(f'{out}/{side}/{name}').convert('RGB')
            image = image.resize((image.width // 2, image.height // 2), Image.LANCZOS)
            shown.append((f'{label}, {look}, {width} wide', image))
    sheet = Image.new('RGB', (sum(i.width + 24 for _, i in shown) + 24, max(i.height for _, i in shown) + 100), (205, 203, 199))
    draw = ImageDraw.Draw(sheet)
    draw.text((24, 14), f'{int(number)}. {title}', font=bold, fill=(25, 25, 25))
    x = 24
    for label, image in shown:
        draw.text((x, 48), label, font=plain, fill=(60, 60, 60))
        sheet.paste(image, (x, 76))
        x += image.width + 24
    sheet.quantize(256, dither=Image.Dither.NONE).save(f'{results}/{number}.png')
