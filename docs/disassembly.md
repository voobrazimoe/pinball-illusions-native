# Disassembly

The assembly source is made from your own copy each time, into `build/`, and
never goes into the repository. The tools need Python 3 with `capstone` and
NASM.

    python3 tools/pmax.py ILLUSION.EXE game
    python3 tools/asm32.py game/ILLUSION.386 build
    python3 tools/asm32.py game/SOURCE/T001.BPC build    # T002 to T004 too

`ILLUSION.EXE` is a pMAX 1.30 loader with an archive behind it. The game
itself is `ILLUSION.386`, a flat 32-bit image, and one module per table,
`SOURCE\T00n.BPC`, with its list of pointers in `T00n.REL`.

`asm32.py` assembles its own output and compares it with the original. All
five programs rebuild byte for byte:

| Program | Instructions | Bytes of code |
| --- | --- | --- |
| ILLUSION.386 | 30752 | 125208 |
| T001.BPC (Law 'n Justice) | 955 | 3465 |
| T002.BPC (Babewatch) | 648 | 2485 |
| T003.BPC (Extreme Sports) | 399 | 1450 |
| T004.BPC (The Vikings) | 1561 | 6213 |

The rest of the images is data, written as `db`. A rebuild proves the bytes,
not that every routine was found: a routine the scan missed would still be
there as data.

## How the code is found

Code and data are mixed and the image has no symbols, so `dis32.py` follows
control flow from the entry point and then guesses, taking an address only if
everything reachable from it decodes cleanly:

- code right after the end of other code;
- code that loads or stores a 68000 register cell;
- code addresses held in data (in a table module the `.REL` file lists them);
- tables of word offsets, the 68000's way to jump by number.

`hints/NAME.hints` corrects the guesses: `entry ADDR`, `data FROM TO`,
`table ADDR STRIDE`, `name ADDR label ; comment`, `var ADDR label ; comment`.

## Translated 68000 code

Most of the game is the Amiga program translated to x86 by a machine. The
68000 registers live in the first 16 dwords of the data segment: A0-A7 at
0-1Ch and D0-D7 at 20h-3Ch. A5 (14h) points at the game state, A4 (10h) at
the current ball or, in the table modules, at the engine's entry table. For
example `mov esi,[0]; mov di,[esi+2]; mov [esi+0xd3e],di` is one or two
68000 instructions.

`main.bin` of the CD32 release (version 1.7, three tables) is the 68000
original in half the size, so that is where to read a routine first.
`tools/hunk.py` reads its hunks. `hints/amiga.map` pairs the routines: from
27980h on, the DOS engine keeps the order of the Amiga source. The DOS
program stays the reference for behaviour, and the only one for The Vikings.

Two routines run small programs from the table data: 2CF20 and 2D16F the
events of a table, 2F4AB the animations of the dot matrix display. Their
command tables at 2D193 (31 commands) and 2F625 (26) hold a word offset to
the command's routine and the length of the command.
