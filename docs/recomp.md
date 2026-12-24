# The translation

`tools/x86go.py` turns the original's code into Go, instruction by
instruction. That is the scaffold of the port: hand-written routines replace
the translated ones one at a time, and each can be checked against the
routine it replaces. The generated Go is made from your own copy, lives in
`build/gen` and never goes into the repository.

    python3 tools/x86go.py game build/gen
    go build -tags recomp -o build/pirecomp ./cmd/pirecomp
    build/pirecomp -game game -table 1 -frames 400 -keys 100:0x3b:1,104:0x3b:0 -shots 399

`game` is the folder `tools/pmax.py` made. The keys and the dump are those of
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

plays all four tables with random keys in both and compares, after every
frame, all of the program's memory, the video memory and the palette. They
are the same over 5000 frames on each table, two of them with two players.

This covers play and the attract mode in the default video mode. The intro,
the table menu, the options and the other video modes are not part of it yet.
The comparison runs without sound; [sound](sound.md) has its own.

`-music mod` or `-music cd` runs `pirecomp` with sound, prints what plays and
saves it with `-wav FILE`.

## Playing it

`cmd/pinballillusions` is the game in a window on Windows and Linux, on the
desktop host shared with Pinball Fantasies and Pinball Dreams (the `trilogy`
Go module). It is a development build without the menu and options.

    CGO_ENABLED=0 GOOS=windows go build -tags recomp -trimpath -ldflags=-H=windowsgui \
        -o build/PinballIllusions.exe ./cmd/pinballillusions

It looks for the unpacked game in `game` beside the program, or where `-game`
says. F1 to F8 start a game for that many players, Shift are the flippers,
Down the plunger, Space a nudge, P pauses, Tab goes to the next table, F9
changes between [CD music and modules](sound.md).

On macOS, with a GOG installer:

    go run ./cmd/piimport setup_pinball_illusions.exe game
    python3 tools/pmax.py game/ILLUSION.EXE game
    tools/build_macos.sh game

The app looks for the folder `game` beside itself, then asks. The choice of
music is kept in `settings.ini`.

    PI_GAME_DIR=$PWD/game go test -tags recomp ./internal/engine

starts a game on every table through the host's interface. With
`PI_CD_GAME_DIR`, a game folder that has the CD's tracks, it also changes
between the CD and the modules.
