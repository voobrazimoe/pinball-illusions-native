#!/usr/bin/env python3
"""Build the Linux packages in release/.

PinballIllusions-Linux-x64.tar.xz is a folder that runs in place (AppRun) and
PinballIllusions-x86_64.AppImage the same folder in one file.

Needs Linux x86_64 with dpkg (Debian or Ubuntu), Go, a C compiler and SDL2's
development files.
AppRun uses the host's libraries when they are complete, so the GPU driver
loads. Otherwise it uses the bundled ones and draws in software.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
NAME = 'pinballillusions'
LOADER = 'ld-linux-x86-64.so.2'
APPRUN = f'''#!/bin/sh
set -eu
appdir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
bin="$appdir/usr/bin/{NAME}"
# Settings go beside this script (or beside the AppImage).
export PF_PORTABLE_EXECUTABLE="$appdir/AppRun"
if [ "${{PF_APPIMAGE_BUNDLED:-0}}" != 1 ]; then
 for host_ld in /lib64/{LOADER} /lib/x86_64-linux-gnu/{LOADER} /usr/lib/{LOADER}; do
  if [ -x "$host_ld" ] && listed=$("$host_ld" --list "$bin" 2>&1) && ! printf '%s' "$listed" | grep -q 'not found'; then
   exec "$bin" "$@"
  fi
 done
fi
export ALSA_CONFIG_DIR="$appdir/usr/share/alsa"
export ALSA_PLUGIN_DIR="$appdir/usr/lib/alsa-lib"
exec "$appdir/usr/lib/{LOADER}" --inhibit-cache --library-path "$appdir/usr/lib" "$bin" "$@"
'''

DESKTOP = f'''[Desktop Entry]
Type=Application
Name=Pinball Illusions
Exec={NAME}
Icon={NAME}
Categories=Game;ArcadeGame;
Terminal=false
'''


def output(*command):
    return subprocess.check_output(command, text=True)


class Bundle:
    """The program's libraries, each with its package's licence."""

    def __init__(self, appdir):
        self.lib = appdir/'usr/lib'
        self.lib.mkdir(parents=True)
        self.sources = {}

    def closure(self, binary):
        listed = output('ldd', str(binary))
        if 'not found' in listed:
            raise SystemExit(listed)
        for source in re.findall(r'(/\S+)\s+\(', listed):
            source = Path(source)
            if self.sources.setdefault(source.name, source) != source:
                raise SystemExit(f'two libraries named {source.name}')
            shutil.copy2(source, self.lib/source.name)

    def alsa(self, appdir):
        """ALSA loads its plugins by itself, so ldd does not list them."""
        shutil.copytree('/usr/share/alsa', appdir/'usr/share/alsa')
        plugins = Path('/usr/lib/x86_64-linux-gnu/alsa-lib')
        (self.lib/'alsa-lib').mkdir()
        for plugin in sorted(plugins.glob('*.so')):
            # these pull in FFmpeg
            if 'a52' in plugin.name or 'lavrate' in plugin.name:
                continue
            shutil.copy2(plugin, self.lib/'alsa-lib'/plugin.name)
            self.sources['alsa-lib/'+plugin.name] = plugin
            self.closure(plugin)

    def packages(self):
        found = {'libasound2-data': None}
        for source in self.sources.values():
            for path in (source, source.resolve()):
                listed = subprocess.run(['dpkg-query', '-S', str(path)], text=True, capture_output=True).stdout
                owners = [line for line in listed.splitlines() if not line.startswith('diversion ')]
                if owners:
                    found[owners[0].split(':')[0]] = None
                    break
            else:
                raise SystemExit(f'no package owns {source}')
        return sorted(found)


def licences(target, packages):
    target.mkdir(parents=True)
    versions = []
    for package in packages:
        shutil.copy2(f'/usr/share/doc/{package}/copyright', target/f'{package}.copyright')
        versions.append(package+' '+output('dpkg-query', '-W', '-f=${Version}\n', package).splitlines()[0])
    shutil.copytree('/usr/share/common-licenses', target/'common-licenses')
    shutil.copy2(ROOT/'LICENSE', target/'LICENSE.txt')
    shutil.copy2(ROOT/'packaging/notices/Go-modules.txt', target)
    shutil.copy2(Path(output('go', 'env', 'GOROOT').strip())/'LICENSE', target/'Go-LICENSE.txt')
    shutil.copy2(ROOT/'packaging/notices/AppImage-runtime-20251108.txt', target)
    (target/'BUILD-SOURCES.txt').write_text(
        'The libraries in usr/lib come unchanged from these distribution packages.\n'
        'Their source: apt source PACKAGE=VERSION, or https://archive.ubuntu.com/ubuntu/pool/\n\n'
        + '\n'.join(versions) + '\n')


def icons(appdir):
    art = ROOT/'art/app-icon/png'
    shutil.copy2(art/f'256/{NAME}.png', appdir)
    (appdir/'.DirIcon').symlink_to(f'{NAME}.png')
    for size in art.iterdir():
        target = appdir/f'usr/share/icons/hicolor/{size.name}x{size.name}/apps'
        target.mkdir(parents=True)
        shutil.copy2(size/f'{NAME}.png', target)
    (appdir/f'{NAME}.desktop').write_text(DESKTOP)
    applications = appdir/'usr/share/applications'
    applications.mkdir(parents=True)
    (applications/f'{NAME}.desktop').write_text(DESKTOP)


def tool(name):
    """A packaging tool, downloaded once and checked against its pin."""
    pin = json.loads((ROOT/'tools/appimage-tools.json').read_text())[name]
    path = ROOT/'build/appimage-tools'/f'{name}-{pin["version"]}'
    if not path.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
        urllib.request.urlretrieve(pin['url'], path)
    if hashlib.sha256(path.read_bytes()).hexdigest() != pin['sha256']:
        raise SystemExit(f'{path}: wrong checksum')
    path.chmod(0o755)
    return str(path)


def main():
    release = ROOT/'release'
    release.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as scratch:
        appdir = Path(scratch)
        binary = appdir/'usr/bin'/NAME
        env = dict(os.environ, GOOS='linux', GOARCH='amd64', CGO_ENABLED='1', CGO_LDFLAGS_ALLOW='-l:.*')
        env.setdefault('CGO_CFLAGS', output('pkg-config', '--cflags', 'sdl2').strip())
        subprocess.run(['go', 'build', '-buildvcs=false', '-trimpath',
                        '-o', str(binary), './cmd/pinballillusions'], cwd=ROOT, env=env, check=True)
        bundle = Bundle(appdir)
        bundle.closure(binary)
        if LOADER not in bundle.sources:
            raise SystemExit('the system loader is missing')
        bundle.alsa(appdir)
        licences(appdir/'usr/share/licenses', bundle.packages())
        shutil.copy2(ROOT/'packaging/recomplauncher.json', appdir)
        shutil.copy2(ROOT/'packaging/README.txt', appdir)
        icons(appdir)
        (appdir/'AppRun').write_text(APPRUN)
        (appdir/'AppRun').chmod(0o755)

        def plain(info):
            info.uid = info.gid = info.mtime = 0
            info.uname = info.gname = ''
            info.mode = 0o755 if info.isdir() or info.mode & 0o111 else 0o644
            return info
        target = release/'PinballIllusions-Linux-x64.tar.xz'
        with tarfile.open(target, 'w:xz') as archive:
            for path in sorted(appdir.iterdir()):
                archive.add(path, arcname=path.name, filter=plain)
        image = release/'PinballIllusions-x86_64.AppImage'
        appdir.chmod(0o755)  # mkdtemp made it private
        subprocess.run([tool('appimagetool'), '--appimage-extract-and-run', '--no-appstream',
                        '--runtime-file', tool('type2-runtime'), str(appdir), str(image)],
                       env=dict(os.environ, ARCH='x86_64'), check=True)
        image.chmod(0o755)
    for made in (target, image):
        print(made, made.stat().st_size, 'bytes')


if __name__ == '__main__':
    main()
