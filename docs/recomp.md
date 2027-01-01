# The translation

`tools/x86go.py` turns the original's code into Go, instruction by
instruction. That is the scaffold of the port: hand-written routines replace
the translated ones one at a time, and each can be checked against the
routine it replaces. The generated Go is made from your own copy, lives in
`build/gen` and never goes into the repository.

    python3 tools/x86go.py game build/gen
    go build -tags recomp -o build/pirecomp ./cmd/pirecomp
    build/pirecomp -game game -table 1 -frames 400 -keys 100:0x3b:1,104:0x3b:0 -shots 399

`game` is the unpacked game, from `cmd/piimport` or `tools/pmax.py`. The keys and the dump are those of
[the oracle](oracle.md).

- Each routine becomes a Go method with all the code its jumps reach. Which
  addresses are routines comes from `dis32.py`: calls, addresses held in code
  and data, and the 68000 program's tables of word offsets. A call to an
  address it missed stops with "no routine at"; add it to `hints/`.
- `internal/x86` is the processor: registers, flags, selectors, memory.
- `internal/dos` is what the program ran on: pMAX, ports, the frame wait. It
  lays out memory like the oracle, so whole memory images can be compared.
- `internal/vga` is the video card.
- The table modules are loaded where there is room, so their routines are
  registered when the game loads the file.

## Checking it

    python3 tools/compare.py game --frames 5000

plays all four tables, and the intro and the menu, with random keys in both and compares, after every
frame, all of the program's memory, the video memory and the palette. They
are the same over 5000 frames on each table, two of them with two players.

`--record` runs it with other [options](program.md), which include the video
mode: 600 frames of each table in 640x480 and 800x600 and 700 of two in
320x240 are the same. The options screen is, with a few keys, and so are
visits from the menu to tables and back.

The comparison runs without sound; [sound](sound.md) has its own.

`-music mod` or `-music cd` runs `pirecomp` with sound, prints what plays and
saves it with `-wav FILE`.

## Routines written by hand

`internal/port` replaces the translation routine by routine with Go that says
what the game does. So far it has the physics: what a ball touches (`touch`),
how it bounces (`bounce`, with the flippers' push, bumpers and slingshots), its
movement and balls that hit each other (`step`, `hit`), nudges, tilt and the
flippers (`controls`). And it has the rules of the tables: lanes, ramps and
holes, targets (`rules`), goals, counters and values that change by themselves
(`goals`), the scripts and modes (`script`), points (`score`) and blinking
lamps (`lamps`). The states of a game are there too: serving, play, lost and
extra balls, the bonus, high scores and their names, pauses, and what a table
shows without a game (`states`). The display has its texts and numbers (`text`)
and its programs, animations and the choice of music (`display`). Drawing has
the balls, flippers and scrolling (`draw`), and lamps and targets (`pictures`,
`targets`, `lamps`). `setup` starts a table anew for a game and for each ball.
`tables` has what each table's module does itself: its setup and the bonus
count, which is the same routine on all four with other data. `games` and
`corridor` are the video games. `sound` asks the
sound driver and the CD. `load` gets a table's files and memory, runs its
states and frees all of it; `screen` has the video modes, the table's picture
and fading, and `flippers` makes the flippers' pictures and shapes. `menu` is
the credits and the choice of a table, with its background in `pattern`, its
text in `pages` and the information about the tables in `info`. `intro` is
the intro, and `options` the options screen, with the lines that the host adds.
`boot` calls these in turn, with the search for an SVGA mode and the picture
shown while files are read. The original's setup of the sound card is left out.

The table's data says what counts when; the code only runs it. The pictures of
the balls are code in the original, one instruction for each pixel;
`ballPicture` reads them from the player's copy. A routine works on the program's memory like the
original, so the rest of the translation runs beside it. `PORTS` in
`tools/x86go.py` lists the addresses; a new routine goes there and into
`Routines` in `port.go`.

The game runs only these, and is built without the translation; `pirecomp` runs
the translation alone. The tests of `internal/port` compare both (`-tags recomp`)
and need `PI_GAME_DIR`, the unpacked game:

- `TestBoot` runs what comes before the intro.
- `TestOptions` changes options and leaves the screen in each way.
- `TestIntro` watches the intro to its end, and skips it at two places.
- `TestMenu` uses all keys of the menu, looks at each table's information and
  at the hidden greetings; `TestCredits` waits for all figures and colours.
- `TestVisits` goes from the menu to each table and back. The port's menu asks
  for less memory, so that a table after it lies elsewhere; from there on only
  the pictures are compared.
- `TestPlay` runs every call both ways during a game and compares the memory.
- `TestRandom` does it for up to three balls anywhere, close together, with
  random speeds, layers and keys.
- `TestRules` collects the scripts, goals, counters, zones and targets that a
  table's data leads to (about 700 commands and 100 goals each) and runs every
  one with random players, counts and states. Kinds of goals that no table has
  stay unchecked.
- `TestDisplay` runs each of the 85 to 101 programs for the display that these
  lead to, alone and with others, and compares the display in every frame.
- `TestDraw` draws balls, flippers, lamps and targets in random places and
  states, on both layers, and runs the holes and the banks of drop targets.
- `TestSetup` resets each table from random states.
- `TestVideoGames` plays the video games of tables 1, 2 and 4 to the end, with
  random keys.
- `TestSound` compares what the driver and the CD are asked for, from random
  states of the music.
- `TestSame` plays 4000 frames on each table with and without the port and
  compares memory and picture after each.
- `TestGames` does that for 12000 frames of whole games with several players,
  extra balls, pauses and names, `TestAttract` for a table without a game, and
  `TestModes` for 1500 frames in each other video mode with other options.

They leave out the 68000's registers and scratch memory of single routines,
which nothing reads afterwards.

## Playing it

The program draws the balls and flippers right after it has waited for the
retrace, and only then works out the next frame. The app therefore takes its
picture after that drawing (`OnDrawn`), where a monitor would, and not when the
wait begins (`OnFrame`, for the check above): keys are then in the very next
picture. `TestLatency` watches over it.

`cmd/pinballillusions` is the game in a window on Windows and Linux, on the
desktop host shared with Pinball Fantasies and Pinball Dreams (the `trilogy`
Go module).

    CGO_ENABLED=0 GOOS=windows go build -trimpath -ldflags=-H=windowsgui \
        -o build/PinballIllusions.exe ./cmd/pinballillusions

The first start asks for the game and unpacks it into `userdata/Data`
(`internal/install`); a folder `game` beside the program with the unpacked files
is used as it is, and `-data-dir` names another place. Space skips the intro and the credits. In the menu the cursor keys and
Enter pick a table or its information, and Esc quits.
On a table, Enter starts a game, and adds a player until the first ball is
launched, as in Pinball Fantasies. F1 to F8 set the number of players. Shift are the
flippers, Down the plunger, Space a nudge, P pauses, Esc and then Y
leaves it for the menu. As in the original, the
plunger always launches at once and with the same force. A ball lost soon
after the launch comes back once by itself.

These keys are the port's, not the original's:

| Key | Does |
| --- | --- |
| Enter | starts a game or adds a player; the original has the number pad's Enter for that, and this one launches, as it still does with the later balls |
| S | the next CRT profile, where the host can draw them |
| M | music and jingles, jingles only, or effects only; the original has on and off |
| F9 | [CD tracks or modules](sound.md) |
| V | the whole table at once, or scrolling |
| H | softer stereo for headphones, on or off |
| F10 | the options, except during a game |

The mouse button launches the ball too.
The whole table needs no drawing of its own: in every video mode the original
keeps it in the video memory, with the display above it.

The display can be at the top or at the bottom: MATRIX on the options screen.
Each view keeps its own place. The scrolling view has it at the bottom at first,
as the original (`matrix` in `settings.ini`, as in Pinball Fantasies), and the
whole table at the top (`matrix-table`).

The options screen also has VIEW, MUSIC, TRACKS (CD or modules) and CRT (where the
host can draw it), which the keys above change as well. They work at once;
leaving without saving takes them back.

HEADPHONES (`headphones` in `settings.ini`: off or on) gives each side of the
finished sound, CD tracks included, the lows of the other, for the hard stereo
of the modules in headphones (`trilogy/headphones`).

ROTATE (`rotate` in `settings.ini`: off, right or left) turns the picture by 90
degrees. The hosts do it, after the CRT profile, so the scanlines stay along the
picture's rows (`hostabi.Turner`); the frame itself is upright. Android does not
offer it. Turning it on shows the whole table, turning it off gives the earlier
view back.

Options, high scores and `settings.ini` are kept in `userdata` beside the
program.

The packages are made by `tools/build_macos.sh`, `tools/build_linux.py` and
`tools/package_release.py`, all three in `.github/workflows`. RecompLauncher
changes the options in `settings.ini` (`internal/engine/launcher.go`).

    go run ./cmd/piimport setup_pinball_illusions.exe game

unpacks the game for tests and tools.

    PI_GAME_DIR=$PWD/game go test ./internal/engine

starts a game on every table through the host's interface. With
`PI_CD_GAME_DIR`, a game folder that has the CD's tracks, it also changes
between the CD and the modules.
