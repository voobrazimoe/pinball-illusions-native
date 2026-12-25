package engine

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// player plays a table at random for as many frames as asked.
type player struct {
	t testing.TB
	r *rand.Rand
}

func (p player) play(frames int, games ...*Engine) {
	p.t.Helper()
	for i := range frames {
		action, down, tilt := uint32(p.r.Intn(2)), p.r.Intn(2) == 0, p.r.Intn(1500) == 0
		for _, e := range games {
			switch {
			case e.State().Mode == modeAttract && i%200 == 100:
				e.Key(keyF1 + 1)
			case e.m.Paused() && i%50 == 49:
				e.Key(keySpace)
			case i%100 < 2:
				e.SetAction(hostabi.Spring, i%100 == 0)
			case i%7 == 0:
				e.SetAction(action, down)
			case tilt:
				e.press(keySpace)
			}
			e.pcm = e.pcm[:0]
			e.step()
			if e.ended {
				p.t.Fatalf("the game ended: %v", e.Err())
			}
		}
		if len(games) == 2 {
			a, b := games[0], games[1]
			if b.m.Screen() != dos.Table { // left; only the one that began there starts the menu afresh
				return
			}
			if i%9 == 0 {
				a.render()
				b.render()
			}
			if !bytes.Equal(a.img.Pix, b.img.Pix) {
				p.t.Fatalf("another picture after %d frames", i)
			}
			if !bytes.Equal(a.pcm, b.pcm) {
				p.t.Fatalf("another sound after %d frames", i)
			}
		}
	}
}

// TestSuspendedGame suspends games at random moments, starts them again as a
// new process does, and plays on in both.
func TestSuspendedGame(t *testing.T) {
	for _, name := range []string{"PI_GAME_DIR", "PI_CD_GAME_DIR"} { // with modules and with CD tracks
		t.Run(name, func(t *testing.T) {
			dir := os.Getenv(name)
			if dir == "" {
				t.Skip(name, "is not set")
			}
			for table := 1; table <= TableCount; table++ {
				t.Run(strconv.Itoa(table), func(t *testing.T) {
					t.Parallel()
					modes := map[uint32]int{}
					state := t.TempDir()
					record := make([]byte, dos.RecordSize)
					record[5] = byte(table - 1) // the resolution
					if err := os.WriteFile(filepath.Join(state, recordFile), record, 0o600); err != nil {
						t.Fatal(err)
					}
					p := player{t, rand.New(rand.NewSource(int64(table)))}
					from := Start{Table: table}
					if table%2 == 0 { // from the menu, which leaves another memory
						from = Start{NoIntro: true}
					}
					a, err := LoadCore(dos.Program{}, dir, state, from, 0)
					if err != nil {
						t.Fatal(err)
					}
					for i := 0; a.m.Screen() != dos.Table; i++ {
						switch {
						case i == 5000:
							t.Fatal("the menu does not start the table")
						case i%200 == 100 && a.m.Choosing():
							a.Key(keyF1 + uint8(table) - 1)
						case i%200 == 100: // the title
							a.Key(keySpace)
						}
						a.step()
					}
					if a.m.Table() != table {
						t.Fatalf("table %d, not %d", a.m.Table(), table)
					}
					p.play(300, a)
					for round := range 12 {
						switch p.play(200+p.r.Intn(2500), a); round % 6 {
						case 3:
							a.Key(keyP)
							p.play(5, a)
						case 4:
							a.Key(keyP)
							if p.play(5, a); a.m.Paused() { // else it leaves the table
								a.Key(keyEsc)
								p.play(5, a)
							}
						case 5:
							if round == 11 { // the name for the high scores, then the menu
								a.Key(keyEsc)
								p.play(30, a)
							}
						}
						mode := a.State().Mode
						modes[mode]++
						if err := a.Suspend(); err != nil {
							t.Fatal(err)
						}
						kept, err := os.ReadFile(filepath.Join(state, SuspendedGame))
						if mode == modeStartup && err != nil { // the game has just been asked for
							a.Resume(a.now)
							continue
						}
						if playing := mode != modeAttract; playing != (err == nil) {
							t.Fatalf("table %d mode %d: kept: %v", table, mode, err)
						}
						if err != nil {
							a.Resume(a.now)
							continue
						}
						other := t.TempDir()
						now, err := os.ReadFile(filepath.Join(state, recordFile))
						if err != nil {
							t.Fatal(err)
						}
						os.WriteFile(filepath.Join(other, recordFile), now, 0o600)
						os.WriteFile(filepath.Join(other, SuspendedGame), kept, 0o600)
						b, err := LoadCore(dos.Program{}, dir, other, Start{NoIntro: true}, 0)
						if err != nil {
							t.Fatal(err)
						}
						if b.State().Table != uint32(table-1) || b.State().Mode < modePlaying {
							t.Fatalf("table %d mode %d did not go on: %+v", table, mode, b.State())
						}
						a.Resume(a.now)
						for _, folder := range []string{state, other} {
							if _, err := os.Stat(filepath.Join(folder, SuspendedGame)); err == nil {
								t.Fatal("the file is still there")
							}
						}
						if mode == modePlaying && a.m.State() == dos.StatePlay {
							for range 3 {
								a.step()
								b.step()
							}
							if !a.m.Paused() || !b.m.Paused() {
								t.Fatal("the ball does not wait")
							}
						}
						p.play(1000, a, b)
						b.Close()
					}
					a.Close()
					if t.Log("suspended in modes", modes); modes[modePaused] == 0 || modes[modeQuestion] == 0 {
						t.Error("not in the pause and the question")
					}
				})
			}
		})
	}
}

// TestSuspendedFile is about when there is a file, and one that is no good.
func TestSuspendedFile(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state := t.TempDir()
	file := filepath.Join(state, SuspendedGame)
	exists := func() bool { _, err := os.Stat(file); return err == nil }
	load := func() *Engine {
		e, err := LoadCore(dos.Program{}, dir, state, Start{NoIntro: true}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e, err := LoadCore(dos.Program{}, dir, state, Start{Table: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := player{t, rand.New(rand.NewSource(1))}
	p.play(900, e)
	e.Suspend()
	e.Close()
	if !exists() {
		t.Fatal("closing a suspended app lost the game")
	}
	good, _ := os.ReadFile(file)
	e = load()
	if s := e.State(); s.Mode < modePlaying || exists() {
		t.Fatalf("%+v, file: %v", s, exists())
	}
	e.Suspend()
	e.Resume(0)
	e.Close()
	if exists() {
		t.Fatal("closing a running game kept it")
	}
	for i := range 40 {
		bad := bytes.Clone(good)
		if i%2 == 0 {
			bad = bad[:p.r.Intn(len(bad))]
		} else {
			bad[p.r.Intn(len(bad))] ^= 1 << p.r.Intn(8)
		}
		os.WriteFile(file, bad, 0o600)
		e = load()
		if e.Err() != nil || e.ended || exists() {
			t.Fatal(e.Err(), e.ended, exists())
		}
		if s := e.State(); s.Mode >= modePlaying && i%2 == 0 {
			t.Fatalf("%+v from a damaged file", s)
		}
		e.step()
		e.Close()
	}
}

func BenchmarkRestore(b *testing.B) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		b.Skip("PI_GAME_DIR is not set")
	}
	state := b.TempDir()
	e, err := LoadCore(dos.Program{}, dir, state, Start{Table: 1}, 0)
	if err != nil {
		b.Fatal(err)
	}
	player{b, rand.New(rand.NewSource(1))}.play(1500, e)
	b.Run("suspend", func(b *testing.B) {
		for range b.N {
			e.keepGame()
		}
	})
	b.Log(e.keep.steps, "frames to play")
	kept, _ := os.ReadFile(filepath.Join(state, SuspendedGame))
	b.Log(len(e.keep.State), "bytes, in the file", len(kept))
	b.Run("restore", func(b *testing.B) {
		for range b.N {
			os.WriteFile(filepath.Join(state, SuspendedGame), kept, 0o600)
			n, err := LoadCore(dos.Program{}, dir, state, Start{NoIntro: true}, 0)
			if err != nil {
				b.Fatal(err)
			}
			n.Close()
		}
	})
}
