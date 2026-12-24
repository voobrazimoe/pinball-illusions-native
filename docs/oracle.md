# Running the original as a reference

`tools/oracle.py` runs ILLUSION.386 without a screen or sound in an x86
emulator (`pip install unicorn`) and is what the port is checked against:

    python3 tools/oracle.py game 1 400 --keys 100:0x3b:1,104:0x3b:0,300:0x1c:1,330:0x1c:0 --shots 399

That starts table 1, presses F1 at frame 100 (one player), pulls the plunger
with Return from frame 300 to 330 and saves frame 399 as `build/shot_399.png`.
All four tables start, attract, serve and launch a ball this way, at more
than 100 frames per second. Two runs with the same keys give the same dump.

What stands in for the DOS extender and the hardware:

- pMAX services: int 92h gives memory blocks, int 93h selectors, interrupt
  vectors and video memory, int 94h the files of the archive. Their meaning
  was read from how the game uses them, so only what it uses is there.
- The options record is empty, as on a first start, or what `--record` gives.
- The sound driver does nothing. Its two timer callbacks (functions 0Eh and
  0Fh) run once per frame from the wait at 298BCh, after all the optional
  work of the frame, which on a slow computer would be cut short.
- The CD has a data track and 50 audio tracks of 80 seconds that never end.
- Tables 1 to 4 skip the intro and the menu. Table 0 shows them, and
  `--args " /O"` the options screen before. There a frame is a turn of the
  wait that the intro (6E26h) and the menu (25C6h) have, or a wait for a key
  in text mode.
- Time, which the intro asks the sound driver for, goes on by one refresh with
  every frame.

The game measures the refresh rate with the timer (9265h) and stores it at
CB8Eh for its speed scaling, but never more than 61. The default mode runs
at 70 Hz, so there it stores 61.
