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

// TestDraw draws balls, flippers, lamps and targets in random places and
// states, each on top of what the ones before left on the screen.
func TestDraw(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(7, uint64(table)))
		by := map[string]port.Routine{}
		for _, x := range g.Routines() {
			by[x.Name] = x
		}
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, rnd)
			if m.Frame < 500 {
				return true
			}
			k := newChecker(m)
			d16 := func(a uint32) uint32 { return uint32(binary.LittleEndian.Uint16(k.mem[a:])) }
			d32 := func(a uint32) uint32 { return binary.LittleEndian.Uint32(k.mem[a:]) }
			p16 := func(a uint32, v int) { binary.LittleEndian.PutUint16(k.mem[a:], uint16(v)) }
			v := d32(0x14)
			b := d32(v + 0x1046)
			start := bytes.Clone(k.mem)
			var drops []uint32
			for l := d32(v + 0x28B6); l < d32(v+0x28B6)+4*0xA0; l += 4 {
				if t := d32(l); t != 0 && d16(t) == 1 {
					drops = append(drops, t)
				}
			}
			lamps := int(m.C.R32(m.C.Base(uint16(d16(0x28C19))))) / 2
			for i := range 400 {
				for j := range 1 + rnd.IntN(3) {
					p16(v+0xD32, j+1)
					b := d32(v + 0x1046 + 4*uint32(j))
					p16(b+0x12, rnd.IntN(319))
					p16(b+0x14, rnd.IntN(583))
					layer := uint32(0x28A6 + 0x18*rnd.IntN(2))
					copy(k.mem[b+0x50:b+0x68], k.mem[v+layer:v+layer+0x18])
				}
				binary.LittleEndian.PutUint32(k.mem[0x10:], b)
				k.compare(by["drawBalls"])
				for range 3 {
					k.mem[0x283BE+1+rnd.IntN(lamps-1)] = byte(-rnd.IntN(2))
				}
				k.compare(by["drawLamps"])
				if len(drops) > 0 {
					t := drops[rnd.IntN(len(drops))]
					binary.LittleEndian.PutUint32(k.mem[0:], t)
					k.mem[0x20] = byte(-rnd.IntN(2))
					k.compare(by["setDrop"])
					k.compare(by["drawDropTargets"])
				}
				for f := range uint32(4) {
					f = d32(v+0x28FE) + f*0x1F7
					end := int(int16(d16(f+0x14))) / 64
					if turn := rnd.IntN(max(end, -end) + 1); end < 0 {
						p16(f+0x1A, -turn)
					} else {
						p16(f+0x1A, turn)
					}
					k.mem[f+0x1F6] = byte(rnd.IntN(2))
				}
				k.compare(by["drawFlippers"])
				k.compare(by["drawTargets"])
				for j := range d16(v + 0xD32) {
					copy(k.mem[0x10:0x14], k.mem[v+0x1046+4*j:])
					k.compare(by["eraseBall"])
				}
				p16(v+0xD5C, rnd.IntN(600))
				p16(v+0xD58, rnd.IntN(int(d16(v+0xD54))+1))
				p16(v+0xD4C, rnd.IntN(5)-2)
				k.compare(by["scroll"])
				k.mem[v+0x98] = byte(-rnd.IntN(2))
				k.compare(by["scrollShow"])
				for _, f := range k.failures[:min(len(k.failures), 4)] {
					t.Error(i, f)
				}
				if len(k.failures) > 0 {
					break
				}
			}
			r := &rules{mem: k.mem, seen: map[uint32]bool{}}
			var holes, lights []uint32
			zones, _ := r.collect(v)
			for i := 0; i < len(zones); i += 2 {
				if z := zones[i+1]; d16(z+8) == 4 {
					holes = append(holes, d32(z+10))
				}
			}
			list := d32(v + 0x28DA)
			for at := list; d16(at) != 0; at += 2 {
				lights = append(lights, list+uint32(int16(d16(at))))
			}
			p32 := func(a, v uint32) { binary.LittleEndian.PutUint32(k.mem[a:], v) }
			// which sound may play depends on the one before, and that is the port's
			k.ignore = [][2]uint32{{0x9F86, 0x9F88}}
			for i := range 25 {
				if len(k.failures) > 0 {
					break
				}
				copy(k.mem, start)
				for j := range uint32(2) {
					h := holes[rnd.IntN(len(holes))]
					k.mem[h] &^= 2
					if rnd.IntN(2) == 0 {
						k.mem[h] |= 2
						p32(h+0x34, holes[rnd.IntN(len(holes))])
					}
					k.mem[h+1] = byte(1 + j)
					top := d32(v+0x2A64) - 4
					p32(top, h)
					p32(v+0x2A64, top)
				}
				if len(drops) > 0 {
					p32(0xFA20, d32(drops[rnd.IntN(len(drops))]+0x22))
					p32(v+0x2AD0, 0xFA20)
				}
				for range 160 {
					if len(lights) > 0 && rnd.IntN(4) == 0 {
						k.mem[lights[rnd.IntN(len(lights))]] = 0xFF
					}
					k.compare(by["targets"])
					k.compare(by["drawTargets"])
					k.compare(by["drawDropTargets"])
				}
				for _, f := range k.failures[:min(len(k.failures), 4)] {
					t.Error("targets", i, f)
				}
			}
			t.Log(k.calls, len(holes), "holes", len(lights), "lights", len(drops), "drop targets")
			copy(k.mem, start)
			return false
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
