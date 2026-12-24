#!/usr/bin/env python3
"""Make the Windows and macOS release archives from the built programs.

usage: package_release.py PINBALLILLUSIONS_EXE MACOS_ZIP

Writes PinballIllusions-Windows-x64.zip and PinballIllusions-macOS-universal.zip to
release/. RecompLauncher picks an archive by the system and processor in its
name and reads recomplauncher.json from its top.
"""
from pathlib import Path
import shutil
import subprocess
import sys
import zipfile

ROOT = Path(__file__).resolve().parent.parent


def add(archive, name, source, mode=0o644):
    info = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
    info.external_attr = (0o100000 | mode) << 16
    info.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(info, Path(source).read_bytes())


def main(exe, app):
    release = ROOT/'release'
    release.mkdir(exist_ok=True)
    goroot = Path(subprocess.check_output(['go', 'env', 'GOROOT'], text=True).strip())
    windows = release/'PinballIllusions-Windows-x64.zip'
    with zipfile.ZipFile(windows, 'w') as archive:
        add(archive, 'pinballillusions.exe', exe, 0o755)
        add(archive, 'LICENSE.txt', ROOT/'LICENSE')
        add(archive, 'Go-modules.txt', ROOT/'packaging/notices/Go-modules.txt')
        add(archive, 'Go-LICENSE.txt', goroot/'LICENSE')
    macos = release/'PinballIllusions-macOS-universal.zip'
    # Append, so the signed app's entries stay as ditto wrote them.
    shutil.copy2(app, macos)
    for target in (windows, macos):
        with zipfile.ZipFile(target, 'a') as archive:
            add(archive, 'README.txt', ROOT/'packaging/README.txt')
            add(archive, 'recomplauncher.json', ROOT/'packaging/recomplauncher.json')
        print(target, target.stat().st_size, 'bytes')


if __name__ == '__main__':
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    main(*sys.argv[1:])
