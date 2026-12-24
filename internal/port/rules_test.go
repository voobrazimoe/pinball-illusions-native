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

// rules finds the records of a table's rules, from its zones and triggers on.
type rules struct {
	mem     []byte
	scripts []uint32
	goals   []uint32
	steps   []uint32 // counters
	at      [][2]uint32
	seen    map[uint32]bool
}

func (r *rules) d16(a uint32) uint16    { return binary.LittleEndian.Uint16(r.mem[a:]) }
func (r *rules) d32(a uint32) uint32    { return binary.LittleEndian.Uint32(r.mem[a:]) }
func (r *rules) p16(a uint32, v uint16) { binary.LittleEndian.PutUint16(r.mem[a:], v) }
func (r *rules) p32(a uint32, v uint32) { binary.LittleEndian.PutUint32(r.mem[a:], v) }

func (r *rules) new(a uint32) bool {
	if a == 0 || r.seen[a] {
		return false
	}
	r.seen[a] = true
	return true
}

func (r *rules) script(s uint32) {
	if !r.new(s) {
		return
	}
	r.scripts = append(r.scripts, s)
	size := []uint32{0, 6, 8, 6, 8, 6, 6, 14, 6, 6, 4, 4, 6, 6, 6, 6, 6, 6, 14, 6, 6, 8, 6, 8, 10, 2, 6, 4, 10, 4, 4, 4}
	been := map[uint32]bool{}
	var from func(at uint32)
	from = func(at uint32) {
		for !been[at] {
			been[at] = true
			c := r.d16(s + 4 + at)
			r.at = append(r.at, [2]uint32{s, at})
			a := r.d32(s + 4 + at + 2)
			switch c {
			case 0:
				return
			case 0xA: // go on elsewhere
				at = a & 0xFFFF
				continue
			case 1, 2, 3, 5, 0xC, 0xE:
				r.goal(a)
			case 9:
				r.script(a)
			case 0xD:
				r.counter(a)
			case 0x17:
				r.goal(a)
				from(uint32(r.d16(s + 4 + at + 6)))
			case 0x1C:
				r.goal(a)
				from(uint32(r.d16(s + 4 + at + 8)))
			case 0x1D, 0x1E:
				from(a & 0xFFFF)
			}
			at += size[c]
		}
	}
	from(0)
}

func (r *rules) goal(a uint32) {
	if !r.new(a) {
		return
	}
	r.goals = append(r.goals, a)
	arg := r.d32(a + 0x34)
	switch r.d16(a + 0x2C) {
	case 6, 0x10, 0x12, 0x15, 0x16:
		r.counter(arg)
	case 0x11:
		r.script(arg)
	case 0x1A:
		for e := arg; ; e += 8 {
			r.script(r.d32(e + 4))
			if r.d16(e+2) >= 0xFF {
				return
			}
		}
	}
}

func (r *rules) counter(c uint32) {
	if !r.new(c) {
		return
	}
	r.steps = append(r.steps, c)
	r.script(r.d32(c + 0x48))
	r.script(r.d32(c + 0x4C))
	for s := c + 0x50; int16(r.d16(s)) >= 0; s += 12 {
		r.script(r.d32(s + 4))
	}
}

// collect finds everything that the zones and triggers lead to, and returns
// each of these with its layer.
func (r *rules) collect(v uint32) (zones, triggers []uint32) {
	for _, layer := range []uint32{0x28A6, 0x28BE} { // as in a ball's record from 50h on
		for z := r.d32(v + layer + 0x14); int16(r.d16(z)) >= 0; z += 14 {
			zones = append(zones, layer, z)
			rec := r.d32(z + 10)
			switch r.d16(z + 8) {
			case 0, 1:
				r.script(r.d32(rec + 6))
			case 4:
				r.script(r.d32(rec + 0x14))
			}
		}
		list := r.d32(v + layer + 0x10)
		for p := list; p < list+4*0xA0; p += 4 {
			tr := r.d32(p)
			if tr == 0 {
				continue
			}
			switch r.d16(tr) {
			case 0:
				r.script(r.d32(tr + 0x10))
				r.script(r.d32(r.d32(tr+0xC) + 0x1A))
			case 2:
				r.goal(r.d32(tr + 2))
			case 1:
				r.script(r.d32(r.d32(tr+0x22) + 0x16))
			default: // one on table 3, which the original could not run
				continue
			}
			triggers = append(triggers, layer, (p-list)/4)
		}
	}
	return zones, triggers
}

// TestRules checks each command and each goal of the tables, and all zones and
// surfaces, with random players, counts and goals that are open or done.
func TestRules(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		rnd := rand.New(rand.NewPCG(4, uint64(table)))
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
			k.ignoreGames(table)
			r := &rules{mem: k.mem, seen: map[uint32]bool{}}
			v := r.d32(0x14)
			b := r.d32(v + 0x1046)
			zones, triggers := r.collect(v)
			t.Logf("%d scripts, %d commands, %d goals, %d counters, %d zones, %d triggers",
				len(r.scripts), len(r.at), len(r.goals), len(r.steps), len(zones)/2, len(triggers)/2)
			cpu, start := *m.C, bytes.Clone(k.mem)
			kinds := map[uint16]int{}
			try := func(f func()) {
				copy(k.mem, start)
				player := rnd.IntN(4)
				r.p16(v+0xD72, uint16(player))
				r.p16(v+0xD74, 1<<player)
				if rnd.IntN(2) == 0 && len(r.scripts) > 0 {
					r.p32(v+0xD5E, r.scripts[rnd.IntN(len(r.scripts))])
				}
				for _, a := range r.goals {
					k.mem[a+1], k.mem[a+2] = byte(rnd.Uint32()), byte(rnd.Uint32()&rnd.Uint32()&rnd.Uint32())
				}
				for _, a := range r.steps {
					for i := range uint32(8) {
						r.p16(a+6+2*i, uint16(rnd.IntN(8)))
						r.p16(a+0x16+2*i, uint16(rnd.IntN(8)))
					}
					// a player has done the first steps, or the original
					// would never find the next one
					done := byte(rnd.Uint32())
					for s := a + 0x50; int16(r.d16(s)) >= 0; s += 12 {
						done &= byte(rnd.Uint32() | rnd.Uint32())
						k.mem[s+2] = done
					}
				}
				for _, a := range r.steps {
					if rnd.IntN(2) == 0 { // the amount is at its limit
						r.p32(a+0x38, 0x99999999)
						r.p32(a+0x3C, 0x99999999)
					}
				}
				for p := r.d32(v + 0x290E); r.d32(p) != 0; p += 4 {
					s := r.d32(p)
					k.mem[s] = byte(rnd.IntN(2))
					if rnd.IntN(2) == 0 {
						copy(k.mem[s+2:s+10], k.mem[s+0x12:s+0x1A])
					}
				}
				for p := r.d32(v + 0x28E6); r.d32(p) != 0; p += 4 {
					r.p16(r.d32(p)+0x26, uint16(rnd.IntN(3)))
				}
				// some goals are in the list, with little time
				last := uint32(0)
				r.p32(v+0x2A32, 0)
				for _, a := range r.goals {
					k.mem[a] &^= 4
					r.p32(a+0x30, 0)
					if rnd.IntN(6) > 0 {
						continue
					}
					k.mem[a] |= 4
					r.p16(a+0x2E, uint16(rnd.IntN(200)-60))
					if last == 0 {
						r.p32(v+0x2A32, a)
					} else {
						r.p32(last+0x30, a)
					}
					last = a
				}
				r.p32(v+0x2A36, last)
				f()
				mem, ports := m.C.Mem, m.C.Ports
				*m.C = cpu
				m.C.Mem, m.C.Ports = mem, ports
			}
			for range 2 {
				for _, c := range r.at {
					try(func() {
						r.p16(c[0]+2, uint16(c[1]))
						r.p16(v+0xD62, uint16(rnd.IntN(4)-1))
						r.p32(v+0xD66, 0)
						r.p32(v+0xD6A, 0)
						k.mem[v+0xD50] = 0
						if rnd.IntN(2) == 0 { // the script of a mode
							r.p32(v+0xD5E, c[0])
							r.p32(v+0x2A22, 0)
							k.compare(by["mode"])
							r.p16(v+0xD62, uint16(rnd.IntN(4)-1))
							k.mem[v+0xD2E] = byte(rnd.IntN(2))
						} else {
							r.p32(v+0xD5E, 0)
							r.p32(v+0x2A22, c[0])
							k.compare(by["scripts"])
						}
						for range 2 {
							k.compare(by["openGoals"])
							k.compare(by["blinkGroups"])
							k.compare(by["slides"])
							k.compare(by["mode"])
						}
					})
					if len(k.failures) > 0 {
						k.failures = append(k.failures, "that was command "+string("0123456789ABCDEF"[r.d16(c[0]+4+c[1])>>4])+string("0123456789ABCDEF"[r.d16(c[0]+4+c[1])&15]))
						break
					}
				}
				for _, a := range r.goals {
					kinds[r.d16(a+0x2C)]++
					try(func() {
						k.mem[a+1], k.mem[a+2] = 0xFF, 0
						r.p32(8, a)
						r.p16(0x38, r.d16(v+0xD72))
						r.p32(0x3C, uint32(r.d16(v+0xD74)))
						k.compare(by["reach"])
						k.compare(by["scripts"])
					})
				}
				for i := 0; i < len(zones); i += 2 {
					layer, z := zones[i], zones[i+1]
					try(func() {
						copy(k.mem[b+0x50:b+0x68], k.mem[v+layer:v+layer+0x18])
						k.mem[b+9] = 0
						r.p16(b+0x12, uint16(int(r.d16(z))-9+rnd.IntN(int(r.d16(z+4)-r.d16(z))+3)))
						r.p16(b+0x14, uint16(int(r.d16(z+2))-9+rnd.IntN(int(r.d16(z+6)-r.d16(z+2))+3)))
						k.mem[v+0xD2F] = byte(rnd.IntN(2))
						rec := r.d32(z + 10)
						switch r.d16(z + 8) {
						case 0, 1:
							if lamp := r.d32(rec + 10); lamp != 0 {
								k.mem[lamp] = byte(rnd.Uint32())
							}
						case 4:
							k.mem[rec+1], k.mem[rec+2], k.mem[b+1] = 0, byte(rnd.IntN(2)), 0
						}
						k.compare(by["zones"])
						r.p16(b+0x12, uint16(rnd.IntN(320)))
						r.p16(b+0x14, uint16(rnd.IntN(580)))
						k.compare(by["zones"])
					})
				}
				for i := 0; i < len(triggers); i += 2 {
					layer, n := triggers[i], triggers[i+1]
					try(func() {
						copy(k.mem[b+0x50:b+0x68], k.mem[v+layer:v+layer+0x18])
						k.mem[b+9] = 0
						r.p16(b+0x6C, uint16(n))
						tr := r.d32(r.d32(b+0x60) + 4*n)
						switch r.d16(tr) {
						case 1:
							bank := r.d32(tr + 0x22)
							k.mem[bank+4] = byte(rnd.IntN(2))
							for o := r.d32(bank); o != 0; o = r.d32(o + 0x1E) {
								k.mem[o+0xB] = byte(min(rnd.IntN(4), 1))
							}
						case 2:
							k.mem[r.d32(tr+2)+1] = 0xFF
						case 0:
							if lamp := r.d32(tr + 4); lamp != 0 {
								k.mem[lamp] = byte(rnd.Uint32())
							}
						}
						k.compare(by["triggers"])
						k.compare(by["triggers"])
						k.compare(by["waitTimers"])
						k.compare(by["countDown"])
						for range 3 {
							k.compare(by["blinkLamps"])
							r.p16(v+0x17B6, uint16(rnd.IntN(4)))
						}
						k.compare(by["scripts"])
					})
				}
				for range 20 {
					try(func() {
						k.mem[v+0xD3C], k.mem[v+0xD3D] = byte(rnd.IntN(2)), byte(rnd.IntN(2))
						k.mem[v+0xE62] = byte(rnd.IntN(2))
						r.p16(v+0xD3A, uint16(rnd.IntN(2)))
						k.mem[r.d32(v+0x2906)] = byte(rnd.IntN(4))
						k.compare(by["launch"])
						r.p32(v+0x181C, r.d32(r.d32(v+0x28DE)))
						r.p16(v+0x1820, uint16(rnd.IntN(4)))
						for range 6 {
							k.compare(by["blinkGroups"])
						}
					})
				}
				if len(k.failures) > 0 {
					break
				}
			}
			copy(k.mem, start)
			for _, f := range k.failures[:min(len(k.failures), 4)] {
				t.Error(f)
			}
			t.Log(k.calls, "kinds of goals", kinds)
			return false
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
