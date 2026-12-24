//go:build recomp

package port_test

import (
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
	"math/rand/v2"
	"slices"
	"testing"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
)

// TestDisplay runs each program for the display that the rules lead to, both
// ways, and compares the display after every frame and the memory at the end.
func TestDisplay(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(5, uint64(table)))
		by := map[string]port.Routine{}
		for _, x := range g.Routines() {
			by[x.Name] = x
		}
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, rnd)
			if m.Frame < 500 {
				return true
			}
			c := m.C
			r := &rules{mem: m.Heap(), seen: map[uint32]bool{}}
			v := r.d32(0x14)
			r.collect(v)
			programs := []uint32{r.d32(v + 0x292A)}
			for _, a := range r.goals {
				programs = append(programs, r.d32(a+0x14), r.d32(a+0x18))
			}
			for _, at := range r.at {
				if a := at[0] + 4 + at[1]; r.d16(a) == 0x11 {
					programs = append(programs, r.d32(a+2))
				}
			}
			slices.Sort(programs)
			programs = slices.Compact(programs)
			if programs[0] == 0 {
				programs = programs[1:]
			}
			layers := [2]uint32{c.Base(r.d16(0x27D00)), c.Base(r.d16(0x27D02))}
			cpu, start, dac := *c, bytes.Clone(r.mem), m.VGA.DAC
			seed := maphash.MakeSeed()
			call := func(name string, ported bool) {
				if ported {
					by[name].Run()
					return
				}
				c.Push(0xFFFFFFFF)
				c.Call(by[name].Addr)
				c.Resume(0xFFFFFFFF)
			}
			stop := 699
			run := func(ported bool, s uint64, list []uint32) (frames []uint64, end []byte) {
				rnd := rand.New(rand.NewPCG(s, 6))
				copy(r.mem, start)
				m.VGA.DAC = dac
				mem := c.Mem
				*c = cpu
				c.Mem, c.Ports = mem, nil
				player := rnd.IntN(8)
				r.p16(v+0xD72, uint16(player))
				r.p16(v+0xD74, 1<<player)
				rec := r.d32(v + 0xD76)
				for i := range uint32(16) {
					if rnd.IntN(3) > 0 && i > 1 || i == 7 {
						r.mem[rec+i] = byte(rnd.IntN(10)<<4 | rnd.IntN(10))
					}
				}
				r.mem[v+0x2A6E], r.mem[v+0x2A6F] = 0, byte(rnd.IntN(100))
				r.mem[v+0x59], r.mem[0x2BAD3] = 0, byte(rnd.IntN(2)*0xFF)
				for f := range stop + 1 {
					if f%200 == 0 && f/200 < len(list) {
						r.p32(0, list[f/200])
						call("showNews", ported)
					}
					r.p16(0xBAD4, uint16(f))
					call("runDisplay", ported)
					call("animate", ported)
					var h maphash.Hash
					h.SetSeed(seed)
					for _, l := range layers {
						h.Write(c.Mem[l : l+160*32])
					}
					h.Write(m.VGA.DAC[:])
					h.Write(r.mem[v+0x2A00 : v+0x2AA0])
					h.Write(r.mem[v+0x50 : v+0x60])
					frames = append(frames, h.Sum64())
				}
				end = bytes.Clone(r.mem)
				for _, s := range scratch {
					clear(end[s[0]:s[1]])
				}
				return frames, end
			}
			drawn, at := 0, []string{}
			for i, p := range programs {
				for k := range uint64(3) {
					list := []uint32{p}
					for range k {
						list = append(list, programs[rnd.IntN(len(programs))])
					}
					s := uint64(i)*3 + k
					want, wantEnd := run(false, s, list)
					got, gotEnd := run(true, s, list)
					for f := range want {
						if got[f] != want[f] {
							stop = f
							run(false, s, list)
							a := bytes.Clone(c.Mem)
							run(true, s, list)
							for i := v; i < uint32(len(r.mem)); i++ {
								x := a[dos.Base+i]
								inScratch := slices.ContainsFunc(scratch, func(s [2]uint32) bool { return i >= s[0] && i < s[1] })
								if x != r.mem[i] && !inScratch && len(at) < 20 {
									at = append(at, fmt.Sprintf("%X: %02X, not %02X", i, r.mem[i], x))
								}
							}
							t.Fatalf("programs %X differ in frame %d: %v", list, f, at)
						}
						if f > 0 && got[f] != got[f-1] {
							drawn++
						}
					}
					if !bytes.Equal(wantEnd, gotEnd) {
						t.Fatalf("programs %X leave another memory", list)
					}
				}
			}
			t.Logf("%d programs, %d different frames", len(programs), drawn)
			return false
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
