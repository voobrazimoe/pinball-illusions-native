#!/usr/bin/env python3
"""Make every icon file from art/app-icon/pi-icon-master.png (needs Pillow and Go)."""
from pathlib import Path
import subprocess

from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parent.parent
ART = ROOT/'art/app-icon'


def scaled(image, size):
    # premultiplied, so transparent pixels do not tint the edge
    return image.convert('RGBa').resize((size, size), Image.LANCZOS).convert('RGBA')


master = Image.open(ART/'pi-icon-master.png').convert('RGBA')
sizes = {size: scaled(master, size) for size in (16, 24, 32, 48, 64, 128, 256, 512)}
for size, image in sizes.items():
    folder = ART/f'png/{size}'
    folder.mkdir(parents=True, exist_ok=True)
    image.save(folder/'pinballillusions.png')
small = [sizes[size] for size in (16, 24, 32, 48, 64, 128)]
sizes[256].save(ART/'pi-icon.ico', append_images=small, sizes=[(i.width, i.width) for i in [*small, sizes[256]]])
# macOS icons keep a margin around the tile: 824 of 1024.
mac = Image.new('RGBA', (1024, 1024))
mac.alpha_composite(scaled(master, 824), (100, 100))
mac.save(ART/'pi-icon.icns', append_images=[scaled(mac, size) for size in (16, 32, 64, 128, 256, 512)])
# Android: the plain tile for old launchers, and an adaptive icon whose
# background carries the tile's own shading out to the edge of the mask.
RES = ROOT/'hosts/android/app/src/main/res'
inner = master.crop((40, 40, 984, 984)).convert('RGB')
corners = Image.new('RGB', (2, 2))
for x in (0, 1):
    for y in (0, 1):
        corners.putpixel((x, y), inner.getpixel((60 + x*820, 60 + y*820)))
background = corners.resize((432, 432), Image.BICUBIC)
feather = Image.new('L', inner.size)
ImageDraw.Draw(feather).rectangle((60, 60, 883, 883), fill=255)
inner.putalpha(feather.filter(ImageFilter.GaussianBlur(24)))
foreground = Image.new('RGBA', (432, 432))
foreground.alpha_composite(scaled(inner, 250), (91, 91))
for name, scale in (('mdpi', 1), ('hdpi', 1.5), ('xhdpi', 2), ('xxhdpi', 3), ('xxxhdpi', 4)):
    folder = RES/f'mipmap-{name}'
    folder.mkdir(parents=True, exist_ok=True)
    scaled(master, int(48*scale)).save(folder/'ic_launcher.png')
    scaled(foreground, int(108*scale)).save(folder/'ic_launcher_foreground.png')
    background.resize((int(108*scale),)*2, Image.LANCZOS).save(folder/'ic_launcher_background.png')
subprocess.run(['go', 'run', 'github.com/akavel/rsrc@v0.10.2', '-arch', 'amd64', '-ico', str(ART/'pi-icon.ico'),
                '-o', str(ROOT/'cmd/pinballillusions/icon_windows_amd64.syso')], cwd=ROOT, check=True)
