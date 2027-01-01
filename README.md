# Pinball Illusions Native

**English** | [Русский](README.ru.md)

Native beta reimplementation of **Pinball Illusions** for modern Windows, Linux, macOS and Android. A sister project of [Pinball Fantasies Native](https://github.com/voobrazimoe/pinball-fantasies-native) and [Pinball Dreams Native](https://github.com/voobrazimoe/pinball-dreams-native).

<p align="center">
  <a href="docs/screenshots/law-n-justice.png"><img src="docs/screenshots/law-n-justice.png" width="24%" alt="Law 'n Justice during a game"></a>
  <a href="docs/screenshots/babewatch.png"><img src="docs/screenshots/babewatch.png" width="24%" alt="Babewatch during a game"></a>
  <a href="docs/screenshots/extreme-sports.png"><img src="docs/screenshots/extreme-sports.png" width="24%" alt="Extreme Sports during a game"></a>
  <a href="docs/screenshots/the-vikings.png"><img src="docs/screenshots/the-vikings.png" width="24%" alt="The Vikings during a game"></a>
</p>

> **Important:** no game files are included. You need your own legally obtained copy of a DOS or Amiga version (the GOG release works). See [which versions work](#supported-versions).

## Quick start

1. Download the build for your system from the [releases page](https://github.com/voobrazimoe/pinball-illusions-native/releases). On Windows `pinballillusions.exe` alone is enough.
2. Start it and choose the GOG installer `setup_….exe` (no need to run it), a GOG installation, a CD image, the folder with `ILLUSION.EXE`, or the images of the Amiga disks. A folder above works too.
3. The files are checked and unpacked into the app's own storage. Your originals are never changed, and the question does not come back.

The CD music is imported too if the copy has it as OGG files, as the GOG release does. Without it the game plays the same pieces from its modules.

### Supported versions

| Version | Choose | Tables | CD music |
|---|---|---|---|
| DOS, CD or GOG | the installer, the installation, the CD image or the folder | 4 | yes, as OGG files |
| DOS, floppy disks | the folder with the installed `ILLUSION.EXE` | 3 | no |
| Amiga CD32 | the `.cue` with all its `.bin` files beside it | 3 | yes |
| Amiga, floppy disks | the folder with the images of all four disks, ADF or IPF | 3 | no |

The Vikings are only in the DOS version on CD. Unpack a ZIP first. All versions play by the rules of the DOS version; the CD32 and Amiga floppy versions bring their own intro and credits. More in [the Amiga versions](docs/amiga.md).

## Features

- All four tables: Law 'n Justice, Babewatch, Extreme Sports and, from the DOS CD version, The Vikings, with their original rules, physics, multiball, video games, music and high scores.
- The original intro, table menu with information about each table, and options screen.
- Native builds for Windows, Linux, macOS and Android, no emulator.
- Scrolling view in the four original resolutions, or the whole table at once, with the score display at the top or the bottom.
- A picture turned by 90 degrees for a monitor on its side, on Windows, Linux and macOS.
- CD tracks or modules, to change at any time.
- Gamepads, CRT profiles (`LOTTES`, `HYLLIAN`, `PI`) and remembered fullscreen.
- 1 to 8 players, as in the original.

## Controls

In the menu:

| Key | Action |
|---|---|
| `F1`–`F4` | Select a table |
| `Up` / `Down` | Move between the tables |
| `Right` / `Left`, or a flipper key | Choose the table's information or the game |
| `Enter`, `Space` | Go there |
| `F10` | Options |
| `Esc` | Quit |

On a table:

| Key | Action |
|---|---|
| `F1`–`F8` | Start a game with 1–8 players |
| `Enter` | Start a game; add a player before the first ball is launched; launch the later balls |
| `Down Arrow`, mouse button | Launch the ball |
| Left/right `Shift`, `Ctrl`, `Alt` (`Option` on macOS) | Left/right flippers |
| `Space` | Nudge; repeated nudges can tilt |
| `P` | Pause |
| `V` | Whole table or scrolling view |
| `M` | Cycle music modes: music and jingles, jingles, effects only |
| `F9` | CD tracks or modules |
| `S` | Cycle CRT profiles |
| `H` | Softer stereo for headphones, on or off |
| `Alt+Enter` (Windows/Linux) | Toggle borderless fullscreen |
| `Option+Return`, `Command+F` or View → Toggle Full Screen (macOS) | Toggle native fullscreen |
| `Esc`, then `Y` | Back to the menu |

The launch always has the same force, as in the original.

On macOS, `F1`–`F10` control brightness and volume unless `Fn` is held, so the digit keys `1`–`9` and `0` do the same as `F1`–`F10`. `Z` / `/` and Left / Right Arrow are alternate flipper keys. If your Mac reports the Shift sides reversed, enable **View → Swap Left/Right Shift**.

On a gamepad:

| Screen | Control | Action |
|---|---|---|
| Menu | D-pad, `A` | Choose and go there |
| Menu | Start / Back | Options / quit |
| Before a game | `A` or Start | Start a game |
| Playing | Shoulders, triggers, D-pad left / right | Flippers |
| Playing | `X` or D-pad down | Launch the ball |
| Playing | `Y` or `B` | Nudge |
| Playing | `A` | Add a player before the first launch |
| Playing | Start / Back | Pause / leave |
| Paused | `A` or Start / `B` or Back | Go on / leave |
| Leave? | `A` / `B` | Yes / no |

Names for the high scores are typed on a keyboard.

## Android

Android 8.1 or later. Install the APK, then tap **Import GOG installer** and pick `setup_….exe`, or **Import game folder** for a folder with `ILLUSION.EXE`, an installed GOG copy or the images of the Amiga disks. The import needs about 400 MB of free space for a while, and for a CD32 image twice the size of the disc.

- The lower corners are the flippers. Pull down on the right side of the table and let go to launch the ball. Tap the middle of the table, or shake the device, to nudge.
- The menu, options, pause and names have buttons on the screen; the menu button opens music, CRT, volume and touch settings.
- An upright screen shows the whole table. On its side the table scrolls, unless VIEW in the options says otherwise.
- Keyboards and gamepads work as on the desktop, and hide the touch controls.

A ball in play waits in the pause when you leave the app. If Android closes it meanwhile, the next start goes on with that game, once: it is not a way to save games.

## Options

`F10` opens the options, except during a game. The original's: 3 or 5 balls, table angle, scrolling, the most balls in a multiball, tilt and resolution. The port adds the view, the place of the score display (each view keeps its own), music, tracks, the CRT profile, headphones and rotation.

`HEADPHONES` softens the stereo for headphones: some of the low tones of each side also reach the other ear, as with speakers. It is off by default, and `H` switches it in the menu and during a game.

**A monitor on its side.** If the system knows about it (a portrait display), go fullscreen and press `V` on a table for the whole table. If the desktop stays wide, set `ROTATE` in the options to `90 RIGHT` or `90 LEFT`: the game turns its own picture on Windows, Linux and macOS and shows the whole table.

CRT runs on the GPU: OpenGL on Windows and Linux, Metal on macOS. Where it is not available, the picture is shown plain.

## Where files go

- **Windows and Linux:** imported files, settings and high scores go to `userdata/` beside the program, or to your user configuration folder if that place is not writable.
- **Android:** the app's private storage; uninstalling the app deletes it.
- **macOS:** `~/Library/Application Support/Pinball Illusions/`, with the imported game in `Data` and scores and settings in `State`. Hold `Option` while the app starts to choose another copy.

To name the game on the command line:

```text
pinballillusions.exe -data-dir "D:\Games\Pinball Illusions"
```

macOS 13 or later is required. The Mac app is ad-hoc signed and not notarized. The Linux package brings its own SDL2: make the AppImage executable and run it, or unpack the `tar.xz` and run `./AppRun`.

## What is implemented

The rules, ball physics, flippers, lamps, score display, video games, menu, intro and options are written by hand in Go, and checked against the original program routine by routine and frame by frame.

This is not DOSBox and not a wrapper around the original executable. The original files are read as data; their x86 code is never executed.

A few things differ on purpose. See [changes from the original](docs/changes-from-original.md).

## Beta limitations

- Small differences in the rules between the releases of the Amiga version are not kept.
- The Android app does not offer `ROTATE`.

## Build and documentation

Building needs Go, plus the Xcode command line tools on macOS or the SDL2 development files on Linux. The Android app needs the Android SDK, NDK 28 and Gradle 9.6. No game files are needed.

```sh
CGO_ENABLED=0 GOOS=windows go build -trimpath -ldflags=-H=windowsgui -o pinballillusions.exe ./cmd/pinballillusions
python3 tools/build_linux.py
tools/build_macos.sh
tools/build_android_engine.sh && gradle -p hosts/android :app:assembleDebug
```

- [Changes from the original](docs/changes-from-original.md)
- [The Amiga versions and the DOS floppy version](docs/amiga.md)
- [The program around the tables](docs/program.md): intro, menu, options, high scores and video modes
- [Sound and music](docs/sound.md)
- [The translation and the tests](docs/recomp.md)
- [Disassembly](docs/disassembly.md) and the [reference runs](docs/oracle.md)

## License and game data

Native code and project-authored material are released under the [MIT License](LICENSE), copyright (c) 2026 voobrazimoe.

Pinball Illusions itself is not relicensed. The original game's data, artwork, music and trademarks are not covered by the MIT license, and this project claims no ownership of them.
