# Pinball Illusions native

A native port of the DOS game Pinball Illusions (1995). Early work: the
original program is taken apart and runs natively in a development build:
intro, table menu, options, the four tables, sound and music.

The game files are not included and never will be. You need your own copy.

- [Disassembly](docs/disassembly.md): how the original program is unpacked and
  rebuilt byte for byte.
- [Reference runs](docs/oracle.md): the original in an emulator, to check the
  port against.
- [The translation](docs/recomp.md): the original's code turned into Go, the
  start of the port.
- [The program around the tables](docs/program.md): intro, menu, options,
  high scores and video modes.
- [Sound and music](docs/sound.md): the sound driver, the modules and the CD.
