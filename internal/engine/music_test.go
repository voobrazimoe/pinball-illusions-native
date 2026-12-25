//go:build recomp

package engine

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// listener runs the game and hears it.
type listener struct {
	t  *testing.T
	e  *Engine
	ns int64
}

func listen(t *testing.T, dir string, from Start, ported, cd bool) *listener {
	t.Helper()
	prog := dos.Program{}
	if !ported {
		prog = dos.Program{Bind: gen.BindProg, Modules: gen.Modules}
	}
	e, err := Load(prog, dir, from, cd, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Close() })
	return &listener{t: t, e: e}
}

// run gives what plays, each change of it once, and the longest silence.
func (l *listener) run(frames int) (heard []string, silence int) {
	l.t.Helper()
	quiet := 0
	for range frames {
		l.ns = l.e.Next()
		if err := l.e.Advance(l.ns, nil); err != nil {
			l.t.Fatal(err)
		}
		if s := l.e.audio.String(); len(heard) == 0 || heard[len(heard)-1] != s {
			heard = append(heard, s)
		}
		quiet++
		pcm := l.e.audio.Render(700)
		for i := 0; i < len(pcm); i += 2 {
			if s := int16(binary.LittleEndian.Uint16(pcm[i:])); s > 100 || s < -100 {
				quiet = 0
				break
			}
		}
		silence = max(silence, quiet)
	}
	return heard, silence
}

func (l *listener) press(keys ...uint8) {
	l.t.Helper()
	for _, k := range keys {
		l.e.Key(k)
		l.run(pulse + 4)
	}
}

// until waits for a mode of the host.
func (l *listener) until(mode uint32) {
	l.t.Helper()
	for range 200 {
		if l.run(5); l.e.State().Mode == mode {
			return
		}
	}
	l.t.Fatalf("mode %d, not %d", l.e.State().Mode, mode)
}

// menu waits for the menu, or its title and credits.
func (l *listener) menu() {
	l.t.Helper()
	for range 200 {
		if l.run(5); l.e.m.Screen() == dos.Menu {
			return
		}
	}
	l.t.Fatalf("mode %d, not the menu", l.e.State().Mode)
}

func musicDirs(t *testing.T) map[string]string {
	dirs := map[string]string{}
	for name, env := range map[string]string{"modules": "PI_GAME_DIR", "CD": "PI_CD_GAME_DIR"} {
		if dir := os.Getenv(env); dir != "" {
			dirs[name] = dir
		}
	}
	if len(dirs) == 0 {
		t.Skip("neither PI_GAME_DIR nor PI_CD_GAME_DIR is set")
	}
	return dirs
}

// TestMenuMusic wants the menu to sound as with the original's code, before
// and after a table.
func TestMenuMusic(t *testing.T) {
	for name, dir := range musicDirs(t) {
		t.Run(name, func(t *testing.T) {
			var heard [2][][]string
			for i, ported := range []bool{false, true} {
				l := listen(t, dir, Start{}, ported, name == "CD")
				menu := func(when string) {
					t.Helper()
					h, silence := l.run(900)
					if silence > 140 {
						t.Errorf("ported %v, menu %s: silent for %d frames: %v", ported, when, silence, h)
					}
					heard[i] = append(heard[i], h)
				}
				l.run(60)
				l.press(keySpace)
				l.menu()
				menu("first")
				l.press(keySpace) // the credits
				l.run(500)
				l.press(keyF1)
				l.until(modeAttract)
				l.run(200)
				l.press(keyEsc, keyY)
				l.menu()
				menu("after a table")
			}
			for i, want := range heard[0] {
				if !slices.Equal(heard[1][i], want) {
					t.Errorf("menu %d plays %q, not %q", i, heard[1][i], want)
				}
			}
		})
	}
}

// TestAttractMusic plays a game on every table and wants music after it.
func TestAttractMusic(t *testing.T) {
	const attract = 1
	for name, dir := range musicDirs(t) {
		for table := 1; table <= TableCount; table++ {
			l := listen(t, dir, Start{Table: table}, true, name == "CD")
			l.run(300)
			l.press(keyEnter)
			l.run(300)
			for i := 0; l.e.m.State() != attract; i++ {
				if i == 100 {
					t.Fatalf("%s, table %d: the game does not end: %v", name, table, l.e.m.State())
				}
				mem := l.e.m.Heap()
				fields := mem[binary.LittleEndian.Uint32(mem[0x14:]):]
				fields[0xD36] = 1   // the last ball
				l.e.press(keyEnter) // the original's launch
				for j := range 15 {
					l.press([]uint8{keyLeft, keyRight}[(i+j/2)%2])
					l.run(20)
				}
			}
			if heard, silence := l.run(3000); silence > 200 {
				t.Errorf("%s, table %d: silent for %d frames after a game: %v", name, table, silence, heard)
			}
		}
	}
}
