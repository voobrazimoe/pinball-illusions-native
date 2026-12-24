//go:build recomp

package port_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
)

// TestSetup resets a table for a new game and for a ball, from random states.
func TestSetup(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(8, uint64(table)))
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, rnd)
			if m.Frame < 500 {
				return true
			}
			k := newChecker(m)
			r := &rules{mem: k.mem, seen: map[uint32]bool{}}
			v := r.d32(0x14)
			r.collect(v)
			start := bytes.Clone(k.mem)
			list := func(at uint32, f func(uint32)) {
				for p := r.d32(v + at); r.d32(p) != 0; p += 4 {
					f(r.d32(p))
				}
			}
			for range 40 {
				copy(k.mem, start)
				player := rnd.IntN(8)
				r.p16(v+0xD72, uint16(player))
				r.p16(v+0xD74, 1<<player)
				list(0x28DE, func(group uint32) {
					k.mem[group+4] = k.mem[group+4]&^1 | byte(rnd.IntN(2))
					for l := r.d32(group); l != 0; l = r.d32(l + 0x10) {
						k.mem[l], k.mem[l+1], k.mem[l+5] = byte(rnd.Uint32()), byte(-rnd.IntN(2)), byte(rnd.Uint32())
						k.mem[l+2] = k.mem[l+2]&^3 | byte(rnd.IntN(4))
					}
				})
				list(0x28E2, func(goal uint32) {
					k.mem[goal+1], k.mem[goal+2] = byte(rnd.Uint32()), byte(rnd.Uint32())
				})
				list(0x28E6, func(c uint32) {
					for i := range uint32(8) {
						r.p16(c+6+2*i, uint16(rnd.IntN(12)))
					}
					r.p16(c+0x26, uint16(rnd.IntN(100)))
				})
				list(0x28EA, func(s uint32) { k.mem[s] |= byte(rnd.IntN(256)) })
				for _, x := range g.Routines() {
					if strings.HasPrefix(x.Name, "reset") {
						k.compare(x)
					}
				}
			}
			copy(k.mem, start)
			for _, f := range k.failures[:min(len(k.failures), 4)] {
				t.Error(f)
			}
			t.Log(k.calls)
			return false
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
