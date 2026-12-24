#!/usr/bin/env python3
"""Make every icon file from art/app-icon/pi-icon-master.png (needs Pillow and Go)."""
from pathlib import Path
import subprocess

from PIL import Image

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
subprocess.run(['go', 'run', 'github.com/akavel/rsrc@v0.10.2', '-arch', 'amd64', '-ico', str(ART/'pi-icon.ico'),
                '-o', str(ROOT/'cmd/pinballillusions/icon_windows_amd64.syso')], cwd=ROOT, check=True)
