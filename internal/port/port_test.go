//go:build recomp

package port_test

import (
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
	"math/rand/v2"
	"os"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
	"pinballillusions/internal/x86"
)

// scratch are the variables that nothing reads after a routine: the 68000's
// registers but A4, A5 and A7, and what the translation keeps between its parts.
var scratch = [][2]uint32{{0x00, 0x10}, {0x18, 0x1C}, {0x20, 0x40}, {0x12815, 0x12860}, {0x25FC9, 0x2600D}}

// checker runs routines both ways, on the same memory.
type checker struct {
	c        *x86.CPU
	mem      []byte // the program's
	before   []byte
	ported   []byte
	calls    map[string]int
	failures []string
}

func newChecker(m *dos.Machine) *checker {
	mem := m.Heap()
	return &checker{c: m.C, mem: mem, before: make([]byte, len(mem)), ported: make([]byte, len(mem)),
		calls: map[string]int{}}
}

// compare runs r's port, then its translation, whose result stays.
func (k *checker) compare(r port.Routine) {
	c := k.c
	ports, cpu := c.Ports, *c
	c.Ports = nil
	copy(k.before, k.mem)
	r.Run()
	flag := r.Flag != nil && r.Flag(c)
	copy(k.ported, k.mem)
	copy(k.mem, k.before)
	mem := c.Mem
	*c = cpu
	c.Mem, c.Ports = mem, nil
	c.Push(0xFFFFFFFF)
	c.Call(r.Addr)
	c.Resume(0xFFFFFFFF)
	c.Ports = ports
	k.calls[r.Name]++
	for _, s := range scratch {
		copy(k.ported[s[0]:s[1]], k.mem[s[0]:s[1]])
	}
	vars := uint32(k.mem[0x14]) | uint32(k.mem[0x15])<<8 | uint32(k.mem[0x16])<<16
	if r.Flag != nil && r.Flag(c) != flag {
		k.failures = append(k.failures, r.Name+": the flag differs")
	}
	if bytes.Equal(k.ported, k.mem) {
		return
	}
	s, n := r.Name+":", 0
	for i := range k.mem {
		if k.ported[i] != k.mem[i] {
			if n++; n <= 12 {
				s += fmt.Sprintf(" %X(vars+%X) %02X->%02X, not %02X;", i, uint32(i)-vars, k.before[i], k.ported[i], k.mem[i])
			}
		}
	}
	k.failures = append(k.failures, s)
}

func machine(t *testing.T, table int) *dos.Machine {
	t.Helper()
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	m, err := dos.Load(dir, dos.Program{Bind: gen.BindProg, Modules: gen.Modules}, table)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func forTables(t *testing.T, f func(t *testing.T, table int)) {
	for table := 1; table <= 4; table++ {
		t.Run(fmt.Sprint(table), func(t *testing.T) { t.Parallel(); f(t, table) })
	}
}

// play presses keys at random.
func play(m *dos.Machine, r *rand.Rand) {
	switch f := m.Frame; {
	case f == 100 || f == 104:
		m.Key(0x3B, f == 100)
	case f > 300 && f%240 == 0:
		m.Key(0x1C, true)
	case f > 300 && f%240 == 30:
		m.Key(0x1C, false)
	case f > 300 && f%5 == 0:
		keys := []uint8{0x2A, 0x36, 0x2A, 0x36, 0x1D, 0x9D, 0x39}
		m.Key(keys[r.IntN(len(keys))], r.IntN(2) == 0)
	}
}

// TestPlay plays with every call of a routine checked.
func TestPlay(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		r := rand.New(rand.NewPCG(1, uint64(table)))
		var k *checker
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, r)
			if m.Frame == 300 {
				k = newChecker(m)
				for _, r := range g.Routines() {
					if r.Name != "moveBalls" { // or it would hide the others
						m.C.Ports[r.Addr] = func() { k.compare(r) }
					} else {
						delete(m.C.Ports, r.Addr)
					}
				}
			}
			return m.Frame < 700 && (k == nil || len(k.failures) == 0)
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
		for _, f := range k.failures[:min(len(k.failures), 3)] {
			t.Error(f)
		}
		t.Log(k.calls)
	})
}

// TestRandom checks the movement from states that play seldom gets to: up to
// three balls anywhere, close to each other, on both layers.
func TestRandom(t *testing.T) {
	const (
		count, list = 0xD32, 0x1046
		size        = 0x76
	)
	forTables(t, func(t *testing.T, table int) {
		m := machine(t, table)
		g := port.Install(m.C, dos.Base)
		r := rand.New(rand.NewPCG(2, uint64(table)))
		by := map[string]port.Routine{}
		for _, x := range g.Routines() {
			by[x.Name] = x
		}
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, r)
			if m.Frame < 420 || m.Frame%40 != 0 {
				return true
			}
			k := newChecker(m)
			cpu, saved := *m.C, bytes.Clone(k.mem)
			put16 := func(a uint32, v int) { k.mem[a], k.mem[a+1] = byte(v), byte(v>>8) }
			put32 := func(a uint32, v int) { put16(a, v); put16(a+2, v>>16) }
			get32 := func(a uint32) uint32 {
				return uint32(k.mem[a]) | uint32(k.mem[a+1])<<8 | uint32(k.mem[a+2])<<16 | uint32(k.mem[a+3])<<24
			}
			v := get32(0x14)
			for range 60 {
				n := 1 + r.IntN(3)
				put16(v+count, n)
				x, y := 10+r.IntN(300), 10+r.IntN(570)
				for i := range n {
					b := get32(v + list + 4*uint32(i))
					put32(0x10, int(b))
					k.mem[b+1], k.mem[b+9] = 0, 0
					px, py := x+r.IntN(36)-18, y+r.IntN(36)-18
					put16(b+0x12, px)
					put16(b+0x14, py)
					put32(b+0x1E, px<<10+r.IntN(1024))
					put32(b+0x22, py<<10+r.IntN(1024))
					put16(b+0x0E, r.IntN(0x1F00)-0xF80)
					put16(b+0x10, r.IntN(0x1F00)-0xF80)
					put16(b+0x26, r.IntN(0x400)-0x200)
					layer := uint32(0x28A6)
					k.mem[b+8] = 0
					if r.IntN(4) == 0 {
						layer, k.mem[b+8] = layer+0x18, 0xFF
					}
					copy(k.mem[b+0x50:b+0x68], k.mem[v+layer:v+layer+0x18])
				}
				for _, key := range []uint32{0xE7E, 0xE7F, 0xEFE, 0xE70, 0xE7C} {
					k.mem[v+key] = byte(-(r.IntN(2)))
				}
				start := bytes.Clone(k.mem)
				k.compare(by["toPlunger"])
				copy(k.mem, start)
				k.compare(by["touch"])
				if !m.C.SF {
					k.compare(by["bounce"])
				}
				k.compare(by["controls"])
				k.compare(by["step"])
				copy(k.mem, start)
				k.compare(by["moveBalls"])
			}
			mem, ports := m.C.Mem, m.C.Ports
			*m.C = cpu
			m.C.Mem, m.C.Ports = mem, ports
			copy(k.mem, saved)
			for _, f := range k.failures[:min(len(k.failures), 3)] {
				t.Error(f)
			}
			if len(k.failures) > 0 {
				t.Logf("%d failures of %v", len(k.failures), k.calls)
			}
			return m.Frame < 1300 && len(k.failures) == 0
		}
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}

// TestSame plays the same game twice, with the routines and with their
// translations, and compares the memory and the picture after every frame.
func TestSame(t *testing.T) {
	forTables(t, func(t *testing.T, table int) {
		const frames = 4000
		type frame struct{ mem, video uint64 }
		seed := maphash.MakeSeed()
		game := func(ported bool, each func(frame) bool) error {
			m := machine(t, table)
			if ported {
				port.Install(m.C, dos.Base)
			}
			r := rand.New(rand.NewPCG(3, uint64(table)))
			mem := make([]byte, len(m.Heap()))
			m.OnFrame = func(m *dos.Machine) bool {
				play(m, r)
				copy(mem, m.Heap())
				for _, s := range scratch {
					clear(mem[s[0]:s[1]])
				}
				var h maphash.Hash
				h.SetSeed(seed)
				for i := range m.VGA.Planes {
					h.Write(m.VGA.Planes[i][:])
				}
				h.Write(m.VGA.DAC[:])
				return each(frame{maphash.Bytes(seed, mem), h.Sum64()}) && m.Frame < frames
			}
			return m.Run()
		}
		want := make(chan frame, 64)
		stop := make(chan struct{})
		defer close(stop)
		go game(false, func(f frame) bool {
			select {
			case want <- f:
				return true
			case <-stop:
				return false
			}
		})
		n := 0
		err := game(true, func(f frame) bool {
			if w := <-want; w != f {
				t.Errorf("frame %d differs: memory %v, picture %v", n, w.mem != f.mem, w.video != f.video)
				return false
			}
			n++
			return true
		})
		if !errors.Is(err, dos.ErrStopped) {
			t.Fatal(err)
		}
	})
}
