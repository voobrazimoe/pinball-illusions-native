# The program around the tables

Addresses are those of ILLUSION.386. It runs the options (32F39h), then the
intro (757Dh) and the table menu (4CFBh), and from then on table (A323h) and
menu in turn.

## Command line

`ILLUSION /O` shows the options before the intro, `/R` sets them back and
clears the high scores, `/S` sets up the sound card. In the port, F10 starts
the program with `/O` and goes on to the menu. Esc in the options ends the
original; the port goes to the menu without saving.

## Options and high scores

pMAX keeps one record of 512 bytes (int 94h AH=6 and 7) at 9Dh. The port saves
it as `illusion.cfg`.

| At | Values |
| --- | --- |
| 0 | balls: 3, 5 |
| 1 | table angle: normal, high, very high, very low, low |
| 2 | scrolling: medium, smooth, fast |
| 3 | most balls in a multiball: 6, 3, 4, 5 |
| 4 | tilt: normal, earthquake |
| 5 | resolution: 360x350, 640x480, 800x600, 320x240 |
| 6 | BIOS number of the SVGA mode that was found |
| 7 | high scores, 50 bytes for each table |

## Video modes

| Mode | Refresh | Seen |
| --- | --- | --- |
| tables, 360x350 | 70 Hz | 336x350 |
| tables, 320x240 | 60 Hz | 320x240 |
| tables, 640x480 | 60 Hz | 336x480 |
| tables, 800x600 | 60 Hz | 336x600, almost the whole table |
| intro | 60 Hz | 320x145 or 320x290 in the middle of 480 lines |
| menu | 70 Hz | 304x224, 16 colors |
| options | 70 Hz | text, 80x25 |

For the two SVGA modes the game tries every BIOS mode number and asks for
its colors and lines (int 10h AH=1Bh; the port leaves out the message about it
after the options), then uses the mode as four planes with
the picture in the middle. `internal/vga` has such modes at 2Eh and 30h.

## Menu

The turning cubes, tubes and rings behind the menu are pictures, 46 of each
with 32x32 pixels, in `chooser\cube.rix`, `tube.rix` and `torus.rix`. The game
tiles the screen with one of them and moves the whole (29FFh). The texts above
them are drawn by code that the program writes for each page (2E35h, 2F14h):
16-bit moves in a straight line. `x86.CPU.Small` runs it.

The menu's routines are called through pointers that have the sum of the
code's own bytes added (4CF2h), so changed code does not run.
[Its music](sound.md) is a module after the intro, and CD track 51 after a
table.

## The hidden greetings

Tab, Caps Lock, left Shift and Ctrl as the last four keys during the title and
the credits open a page of greetings (4871h), which Esc leaves for the menu. The
hosts send the last three as keys for this, and the engine lets them through
only there: everywhere else they are flippers.
