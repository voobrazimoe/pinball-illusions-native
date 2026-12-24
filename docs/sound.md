# Sound and music

The game talks to a sound driver (`*.SDR`) through one far entry with a
function number, and to the CD through MSCDEX. `internal/dos/audio.go`
answers both.

## The driver

`internal/sound` is written after `SB16.SDR`. It differs from the players of
Pinball Fantasies and Pinball Dreams, so it is not the shared `modplayer`:

- Two modules are loaded, `MUSIC.MOD` and `MUSIC2.MOD` (The Vikings have only
  the first). A position is a slot and an order.
- A jingle (function 0Ah) remembers where the music was. It ends where its
  module jumps onto itself; the driver then tells the game, and at the next
  row the music goes on. A position asked for meanwhile (function 8) only
  changes where to return.
- The game's effects take voice 4: a sample of a module (function 7) or raw
  samples (function 9). Meanwhile the notes on that voice are lost; after it
  the voice stays silent until the next note.
- It knows more effects than the other two games' players: E1, E2, E6, E9 and
  EA to EE. Effect 5 only holds the note, as in the driver. A slide below
  period 0 wraps to a very low note, which the driver does too.

`tools/sdroracle.py` runs the player of the original driver in unicorn. The
test compares order, row, speed, period, volume and pitch after every tick,
with random positions and jingles:

    PI_GAME_DIR=$PWD/game go test ./internal/sound

The mix is that of the other two ports: 48 kHz, two-point interpolation,
Amiga panning for the music (voices 1 and 4 left, 2 and 3 right), effects in
the middle.

## The CD

The CD version plays CD tracks for the attract mode and a few events. The
module goes on at volume 0 meanwhile. The same record that names the track
also names the module's position for that piece, so every piece exists as a
module too.

- **CD** (the default) plays `MUSIC/TrackNN.ogg` in the game's folder, as GOG
  ships them. A piece without its track plays from the module.
- **MOD** plays everything from the modules.

F9 changes between them while playing, and the choice is kept (`tracks` in
`settings.ini`). So does TRACKS on the options screen. M (`music`) mutes the background music, or the jingles too.

The intro and the first menu play a module of their own. After a table, the menu
plays CD track 51 and holds its module at the start, then the module. With MOD
or without the track, the module starts at once.

Two things are different on purpose. The tunes for the end of a game on tables
2 and 4 stop for good, so the original's attract mode stays silent after them;
those of tables 1 and 3 lead back to the attract music. The port starts that
music on tables 2 and 4 too.

And the game measures a track in frames but
counts at most 61 a second, so in the default 70 Hz mode it would cut every
track short by an eighth. The port waits for the end of the track.
