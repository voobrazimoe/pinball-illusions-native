//go:build recomp

package port_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
)

// TestSound compares what the driver and the CD are asked for, from random
// states of the music.
func TestSound(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(10, uint64(table)))
		m.OnFrame = func(m *dos.Machine) bool {
			if m.Frame < 300 {
				return true
			}
			c := m.C
			k := newChecker(m)
			r := &rules{mem: k.mem, seen: map[uint32]bool{}}
			var log []string
			busy := false
			entry := c.Base(r.d16(0x98A4)) + r.d32(0x98A0) - c.Code
			driver, interrupt := c.Funcs[entry], c.Int
			defer func() { c.Funcs[entry], c.Int = driver, interrupt }()
			c.Funcs[entry] = func() {
				s := fmt.Sprintf("driver %X", c.EAX)
				switch c.EAX {
				case 7:
					s += fmt.Sprintf(" %X %X %X", c.CX(), c.BX(), c.DL())
				case 8, 0xA:
					s += fmt.Sprintf(" %X %X", c.CL(), c.BL())
				case 9:
					s += fmt.Sprintf(" %X %X %X %X", c.FSB+c.ESI, c.ECX, c.BX(), c.DL())
				case 0xC:
					s += fmt.Sprintf(" %X", c.BX())
				case 0x12:
					s += fmt.Sprintf(" %X", c.DL())
				}
				log = append(log, s)
				isBusy := c.EAX == 0x12 && busy
				driver()
				if isBusy {
					c.EAX = 1
				}
			}
			c.Int = func(n byte) {
				if n == 0x2F {
					c.SetAH(0x13)
					ax, bx := c.EAX, c.EBX
					interrupt(0x93)
					request := c.Mem[c.Base(c.AX()):][:100]
					log = append(log, fmt.Sprintf("CD %X %X", c.CX(), request))
					c.EAX, c.EBX = ax&^0xFF00|0x1500, bx
				}
				interrupt(n)
			}
			v := r.d32(0x14)
			start := bytes.Clone(k.mem)
			some := func(values ...int) int { return values[rnd.IntN(len(values))] }
			for range 800 {
				copy(k.mem, start)
				busy = rnd.IntN(2) == 0
				r.p16(v+0x2A80, uint16(some(0, 0, 2+rnd.IntN(49))))
				r.p16(v+0x2A84, uint16(some(0, 1, -1, -2)))
				r.p16(v+0x2A88, uint16(rnd.IntN(60)))
				r.p16(v+0x2A8A, uint16(rnd.IntN(2)))
				k.mem[v+0x59], k.mem[v+0x5A] = byte(rnd.IntN(8)), byte(rnd.IntN(8))
				k.mem[0x9CE5] = byte(some(0, 0, 0xFF))
				r.p16(0x9CE6, uint16(some(0, rnd.IntN(60))))
				binary.LittleEndian.PutUint32(k.mem[0x9DBD:], uint32(some(1, 1, 0, 5)))
				binary.LittleEndian.PutUint32(k.mem[0x9DC1:], uint32(2+rnd.IntN(45)))
				k.mem[0x9DC5], k.mem[0x9DC6] = byte(some(0, 0xFF)), byte(some(0, 0xFF))
				k.mem[0x9C6B] = byte(some(0, 0, 0xFF))
				r.p16(0x9CA0, uint16(some(0, 0x100)))
				r.p16(0x9CA2, uint16(some(0, 0x100)))
				k.mem[0x9CA4], k.mem[0x9CA5] = byte(some(0, 0xC0)), byte(some(0, 0xC0))
				r.p16(0x9F86, uint16(rnd.IntN(5)))
				// a record for the effects
				record := uint32(0x9A46)
				for i := range uint32(0x1A) {
					k.mem[record+i] = byte(rnd.IntN(5))
				}
				state := bytes.Clone(k.mem)
				for _, x := range g.Routines() {
					if !slices.Contains([]string{"stopMusic", "goOnMusic", "sound", "moduleSound", "musicFrame"}, x.Name) {
						continue
					}
					copy(k.mem, state)
					binary.LittleEndian.PutUint32(k.mem, record)
					log = nil
					at, run := 0, x.Run
					x.Run = func() { run(); at = len(log) }
					k.compare(x)
					if !slices.Equal(log[:at], log[at:]) {
						t.Fatalf("%s asks\n%q, not\n%q", x.Name, log[:at], log[at:])
					}
				}
			}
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
