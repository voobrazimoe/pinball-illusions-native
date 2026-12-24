//go:build recomp

package port_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"testing"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
)

// gameScratch is what the video games keep between their parts, from where the
// table's module lies.
var gameScratch = map[int][][2]uint32{
	1: {{0x9A44, 0x9A46}, {0xA193, 0xA19F}},
	4: {{0x97E4, 0x97E5}, {0x9874, 0x9878}, {0xB1E7, 0xB1F7}},
}

// moduleAt is where the table's module lies.
func moduleAt(mem []byte) uint32 {
	get := func(a uint32) uint32 { return binary.LittleEndian.Uint32(mem[a:]) }
	return get(get(0x14)+0x2946) - 0xB5
}

// ignoreGames leaves out what only the translation of the games keeps.
func (k *checker) ignoreGames(table int) {
	base := moduleAt(k.mem)
	for _, s := range gameScratch[table] {
		k.ignore = append(k.ignore, [2]uint32{base + s[0], base + s[1]})
	}
}

// TestVideoGames plays the games on the display, and sets up the tables, with
// the bonus factors that players keep.
func TestVideoGames(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(9, uint64(table)))
		m.OnFrame = func(m *dos.Machine) bool {
			if m.Frame < 300 {
				return true
			}
			k := newChecker(m)
			k.ignoreGames(table)
			r := &rules{mem: k.mem, seen: map[uint32]bool{}}
			by := map[string]port.Routine{}
			base := moduleAt(k.mem)
			for _, x := range g.TableRoutines() {
				by[x.Name] = x
			}
			if len(by) == 0 {
				t.Fatal("no routines")
			}
			v := r.d32(0x14)
			binary.LittleEndian.PutUint32(k.mem[0x10:], 0x2CD10)
			start := bytes.Clone(k.mem)
			over := 0
			for round := range 24 {
				copy(k.mem, start)
				player := rnd.IntN(8)
				r.p16(v+0xD72, uint16(player))
				r.p16(v+0xD74, 1<<player)
				r.p16(r.d32(v+0xD76)+0x12, uint16(2*rnd.IntN(6)))
				for _, name := range []string{"newTableGame", "newTableBall", "beginVideoGame"} {
					if x, ok := by[name]; ok {
						k.compare(x)
					}
				}
				x, ok := by["stepVideoGame"]
				if !ok {
					continue
				}
				if table == 1 && round%2 != 0 { // nearly won
					r.p16(base+0xA19F, uint16(23+rnd.IntN(6)))
					r.p16(base+0xA1A1, uint16([]int{1, 40}[round/2%2]))
				}
				if table == 4 && round%2 != 0 {
					k.mem[base+0xACD4] = byte(4 * rnd.IntN(18))
					for i := range uint32(8) {
						k.mem[base+0xACBA+i] = 0x6C
					}
				}
				for frame := range 2000 {
					if rnd.IntN(12) == 0 {
						k.mem[v+0x2A7B] = byte(-rnd.IntN(2))
						k.mem[v+0x2A7C] = byte(-rnd.IntN(2) & -rnd.IntN(2))
					}
					if rnd.IntN(1500) == 0 || table == 2 && rnd.IntN(200) == 0 {
						k.mem[v+0xF1] = 0x1C
					}
					binary.LittleEndian.PutUint32(k.mem[0x10:], 0x2CD10)
					// When the last visitor ends the game, the original goes on with
					// a wrong address for the corridors after it, which start
					// anew in the next game.
					ignore := k.ignore
					if table == 4 && bytes.IndexByte(k.mem[base+0xACBA:][:8], 0x6F) >= 0 {
						k.ignore = append(k.ignore, [2]uint32{base + 0xACB8, base + 0xACCA})
					}
					k.compare(x)
					k.ignore = ignore
					if len(k.failures) > 0 {
						t.Fatalf("round %d, frame %d: %s", round, frame, k.failures[0])
					}
					if !m.C.ZF {
						over++
						break
					}
				}
			}
			for _, f := range k.failures[:min(len(k.failures), 4)] {
				t.Error(f)
			}
			t.Log(k.calls, over)
			return false
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
