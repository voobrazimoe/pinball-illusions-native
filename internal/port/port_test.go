//go:build recomp

package port_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/maphash"
	"image"
	"math/rand/v2"
	"os"
	"sync/atomic"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
	"pinballillusions/internal/x86"
)

// scratch are the variables that nothing reads after a routine: the 68000's
// registers but A4, A5 and A7, and what the translation keeps between its parts.
var scratch = [][2]uint32{{0x00, 0x10}, {0x18, 0x1C}, {0x20, 0x40}, {0x12815, 0x12860}, {0x25FC9, 0x2600D},
	// the menu
	{0x0131B, 0x0131D}, {0x0140A, 0x0150C}, {0x0153C, 0x01540}, {0x0154C, 0x01550}, {0x01554, 0x01890},
	{0x02E31, 0x02E35}, {0x03B47, 0x03B4B}, {0x03B4F, 0x03B72}, {0x05D67, 0x05DCF}, {0x05E1D, 0x05E21},
	// the intro
	{0x01550, 0x01554}, {0x0618D, 0x061D9}, {0x35EDC, 0x35F1B}, {0x0634E, 0x06352}, {0x06354, 0x06356}, {0x0635E, 0x06360}, {0x06380, 0x0698A}, {0x08118, 0x08134},
	{0x0813C, 0x08A3C}, {0x08D3C, 0x0903D},
	// the options
	{0x30D80, 0x30DC0}, {0x331BC, 0x331C6},
	// loading
	{0x0933E, 0x0933F}, {0x0911E, 0x0911F}, {0x098FE, 0x09944}, {0x0A320, 0x0A322}, {0x0A113, 0x0A117}, {0x0A2BB, 0x0A2C7}, {0x0A322, 0x0A323},
	{0x0A72B, 0x0AA2B}, {0x0B5B2, 0x0B5B6}, {0x0B721, 0x0B725}, {0x0B735, 0x0B743},
	{0x0BADE, 0x0BAE2}, {0x15279, 0x1527F}, {0x156BE, 0x156C3}, {0x16398, 0x16399}, {0x167E3, 0x167E4},
	{0x2712E, 0x27136}, {0x28C15, 0x28C19},
	// numbers and fonts
	{0x10102, 0x1010A}, {0x26ECB, 0x26ED3}, {0x276EA, 0x27723}, {0x27321, 0x27338}, {0x27A7D, 0x27A7E},
	{0x30581, 0x30585}, {0x30782, 0x30784},
	// pictures
	{0x28BFC, 0x28C05}, {0x28C31, 0x28C39}, {0x28C41, 0x28C45}, {0x29426, 0x2942C},
	{0x3719D, 0x371A0}, {0x38D9D, 0x38DA0}, {0x3A99D, 0x3A9A0}, {0x3C59D, 0x3C5A0}}

// checker runs routines both ways, on the same memory.
type checker struct {
	c        *x86.CPU
	screen   *[4][0x10000]byte
	mem      []byte // the program's
	before   []byte
	ported   []byte
	ignore   [][2]uint32 // more scratch
	calls    map[string]int
	failures []string
}

func newChecker(m *dos.Machine) *checker {
	mem := m.Heap()
	return &checker{c: m.C, screen: &m.VGA.Planes, mem: mem, before: make([]byte, len(mem)), ported: make([]byte, len(mem)),
		calls: map[string]int{}}
}

// compare runs r's port, then its translation, whose result stays.
func (k *checker) compare(r port.Routine) {
	c := k.c
	ports, cpu := c.Ports, *c
	c.Ports = nil
	copy(k.before, k.mem)
	screen := *k.screen
	r.Run()
	flag := r.Flag != nil && r.Flag(c)
	copy(k.ported, k.mem)
	copy(k.mem, k.before)
	drawn := *k.screen
	*k.screen = screen
	mem := c.Mem
	*c = cpu
	c.Mem, c.Ports = mem, nil
	c.Push(0xFFFFFFFF)
	c.Call(r.Addr)
	c.Resume(0xFFFFFFFF)
	c.Ports = ports
	k.calls[r.Name]++
	for _, s := range append(k.ignore, scratch...) {
		copy(k.ported[s[0]:s[1]], k.mem[s[0]:s[1]])
	}
	vars := uint32(k.mem[0x14]) | uint32(k.mem[0x15])<<8 | uint32(k.mem[0x16])<<16
	if r.Flag != nil && r.Flag(c) != flag {
		k.failures = append(k.failures, r.Name+": the flag differs")
	}
	if drawn != *k.screen {
		s, n := r.Name+" draws:", 0
		for p := range drawn {
			for a, want := range k.screen[p] {
				if got := drawn[p][a]; got != want {
					if n++; n <= 12 {
						s += fmt.Sprintf(" pixel %d,%d: %02X, not %02X;", a%84*4+p, a/84-64, got, want)
					}
				}
			}
		}
		k.failures = append(k.failures, s)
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
	return load(t, dos.Program{Bind: gen.BindProg, Modules: gen.Modules}, table)
}

func load(t *testing.T, prog dos.Program, table int) *dos.Machine {
	t.Helper()
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	m, err := dos.Load(dir, prog, table)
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
			if k == nil && m.Frame >= 300 && m.State() == 4 {
				k = newChecker(m)
				k.ignoreGames(table)
				for _, r := range g.Routines() {
					if r.Name != "moveBalls" && !r.Waits { // or they would hide the others
						m.C.Ports[r.Addr] = func() { k.compare(r) }
					} else {
						delete(m.C.Ports, r.Addr)
					}
				}
			}
			return m.Frame < 1300 && (k == nil || len(k.failures) == 0)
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
				x, y := 16+r.IntN(276), 16+r.IntN(564) // no ball gets out, where bringBack differs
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
func TestSame(t *testing.T) { same(t, 4000, play) }

// TestGames does the same for whole games, with bonuses and names: the balls
// get lost quickly, and every score is a high score.
func TestGames(t *testing.T) {
	same(t, 12000, func(m *dos.Machine, r *rand.Rand) {
		f := m.Frame
		if f == 100 { // before the first game
			mem := m.Heap()
			v := binary.LittleEndian.Uint32(mem[0x14:])
			for i := range uint32(5) {
				clear(mem[v+0xCFC+10*i+3:][:7])
			}
		}
		if f > 300 && f%400 == 0 { // it is the last ball, or there is an extra ball
			mem := m.Heap()
			v := binary.LittleEndian.Uint32(mem[0x14:])
			if r.IntN(3) > 0 {
				mem[v+0xD36] = 1
			} else {
				mem[binary.LittleEndian.Uint32(mem[v+0xD76:])+0x10] = 1
			}
		}
		if f > 300 && f%400 == 90 { // factors and combos for the bonus
			mem := m.Heap()
			get := func(a uint32) uint32 { return binary.LittleEndian.Uint32(mem[a:]) }
			v := get(0x14)
			base := moduleAt(mem)
			combos, factor := uint32(0), 2*r.IntN(6)
			switch get(v+0x2926) - base {
			case 0x37AD:
				combos = 0x5750
			case 0x370D:
				combos, factor = 0x494C, r.IntN(6)
			case 0x36D1:
				combos = 0x55FC
			}
			mem[get(v+0xD76)+0x12] = byte(factor)
			if combos != 0 {
				mem[base+combos+2*uint32(mem[v+0xD72])] = byte(r.IntN(3) * r.IntN(20) / 2)
			}
		}
		press := func(keys ...uint8) { m.Key(keys[r.IntN(len(keys))], true) }
		switch {
		case f < 120:
		case f%50 == 10: // releases what the others press
			for k := range uint8(0x9D) {
				m.Key(k, false)
			}
		case f%50 == 0: // launch, or the end of a name
			if m.State() != dos.StateName || r.IntN(8) == 0 {
				press(0x1C)
			}
		case f%50 == 20:
			press(0x1E, 0x30, 0x0E, 0x02, 0x2C)
		case f%400 == 30 && f/3000%2 == 0: // players
			press(0x3B, 0x3C, 0x3D)
		case f%700 == 40: // a pause
			press(0x19)
		case f%50 == 45: // Esc asks whether to quit, but not during play
			mem := m.Heap()
			paused := mem[binary.LittleEndian.Uint32(mem[0x14:])+0xE5F] != 0
			if st := m.State(); r.IntN(3) == 0 && (paused || st == 1 || st == dos.StateServe && r.IntN(3) == 0) {
				press(0x01)
			}
		case f%50 == 25:
			press(0x2A, 0x36, 0x39)
		case f%350 == 35: // more players, the sound, and the debugging key
			press(0x9C, 0x32, 0x7F)
		}
	})
}

// TestAttract does it without a game, with Esc and then another key at times.
func TestAttract(t *testing.T) {
	same(t, 6000, func(m *dos.Machine, r *rand.Rand) {
		if f := m.Frame; f > 5000 {
			m.Key([]uint8{0x01, 0x31, 0x7F}[f/20%3], f%20 < 10)
		}
	})
}

// TestModes does it in the other video modes, each with other options: balls,
// table angle, scrolling, multiball, tilt and the mode.
func TestModes(t *testing.T) {
	for name, options := range map[string][]byte{
		"640x480": {1, 1, 1, 1, 1, 1}, "800x600": {0, 3, 2, 2, 0, 2}, "320x240": {1, 4, 0, 3, 1, 3},
	} {
		t.Run(name, func(t *testing.T) { sameWith(t, options, 1500, play) })
	}
}

func same(t *testing.T, frames int, play func(*dos.Machine, *rand.Rand)) {
	sameWith(t, nil, frames, play)
}

// TestVisits goes from the menu to each table and back.
func TestVisits(t *testing.T) {
	var seen [5]atomic.Bool
	sameRun(t, 0, nil, 7000, func(m *dos.Machine, r *rand.Rand) {
		const (
			escape, y, down, enter, space = 0x01, 0x15, 0x50, 0x1C, 0x39
			each                          = 1400 // frames for a visit
		)
		seen[m.Table()].Store(true)
		visit, at := m.Frame/each, m.Frame%each
		press := func(key uint8, from, to int) {
			if at == from || at == to {
				m.Key(key, at == from)
			}
		}
		switch m.Screen() {
		case dos.Menu:
			press(space, 300, 310)
			for i := range visit % 4 {
				press(down, 360+60*i, 370+60*i)
			}
			press(enter, 560, 570)
			press(y, 1390, 1395) // after the fade, when the original has the menu get the keys
		case dos.Table:
			if at < 1200 {
				play(m, r)
			}
			if at == 1250 && visit%2 == 0 { // a new high score, to be saved
				mem := m.Heap()
				mem[binary.LittleEndian.Uint32(mem[0x14:])+0xCFC]++
			}
			press(escape, 1300, 1310)
			press(y, 1310, 1390)
		}
	})
	for i := range seen {
		if !seen[i].Load() {
			t.Errorf("table %d was not visited", i)
		}
	}
}

func sameWith(t *testing.T, options []byte, frames int, play func(*dos.Machine, *rand.Rand)) {
	forTables(t, func(t *testing.T, table int) { sameRun(t, table, options, frames, play) })
}

// TestMenu shows the credits and the greetings, moves the cursor, looks at the
// information about each table, and quits.
func TestMenu(t *testing.T) {
	const (
		escape, enter, space  = 0x01, 0x1C, 0x39
		up, left, right, down = 0x48, 0x4B, 0x4D, 0x50
	)
	keys := map[int]uint8{1200: 0x0F, 1202: 0x3A, 1204: 0x2A, 1206: 0x1D, 2300: escape,
		2500: down, 2550: right, 2600: left, 2650: up, 2660: up, 2700: right, 2750: enter, 3700: escape,
		8300: 0x3C, 8302: escape}
	for table := range 3 {
		at := 3900 + 1400*table
		keys[at], keys[at+30], keys[at+60], keys[at+1260] = down, right, space, escape
	}
	sameRun(t, 0, nil, 9000, func(m *dos.Machine, r *rand.Rand) {
		if key, ok := keys[m.Frame]; ok {
			m.Key(key, true)
		}
	})
}

// TestCredits lets them go on through all colours and figures, and quits.
func TestCredits(t *testing.T) {
	sameRun(t, 0, nil, 9000, func(m *dos.Machine, r *rand.Rand) {
		if m.Frame == 8600 {
			m.Key(0x01, true)
		}
	})
}

// TestIntro watches the intro to its end and beyond, and skips it at two places.
func TestIntro(t *testing.T) {
	for name, skip := range map[string]int{"all": -1, "start": 500, "text": 5000} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sameRun(t, withIntro, nil, max(9000, skip+500), func(m *dos.Machine, r *rand.Rand) {
				if m.Frame == skip || m.Frame == skip+5 {
					m.Key(0x39, m.Frame == skip)
				}
			})
		})
	}
}

// These are no tables: the run begins with the intro, or with the options and
// then the menu.
const (
	withIntro   = -1
	withOptions = -2
)

// TestOptions changes options, and leaves in each way.
func TestOptions(t *testing.T) {
	const up, down, enter, space, escape = 0x48, 0x50, 0x1C, 0x39, 0x01
	change := []uint8{up, enter, down, enter, enter, enter, enter, enter, enter, down, space, down, enter, enter,
		0x1E, down, enter, down, enter}
	for name, keys := range map[string][]uint8{
		// 320x240: for the SVGA modes the original shows a message first
		"save":      append(change[:len(change):len(change)], enter, enter, down, down, enter),
		"unchanged": {down, down, down, down, down, down, down, enter},
		"leave":     append(change[:len(change):len(change)], enter, enter, enter, down, enter),
		// ends the program
		"escape": append(change[:len(change):len(change)], escape),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sameRun(t, withOptions, []byte{0, 0, 0, 0, 0, 0}, 600, func(m *dos.Machine, r *rand.Rand) {
				if i := m.Frame / 7; m.Frame%7 == 0 && i < len(keys) {
					m.Key(keys[i], true)
				}
			})
		})
	}
}

// sameRun does it for one table, or from the menu on.
func sameRun(t *testing.T, table int, options []byte, frames int, play func(*dos.Machine, *rand.Rand)) {
	type frame struct {
		mem, video uint64
		state      uint16
	}
	seed, replay := maphash.MakeSeed(), false
	var planes [2][4][0x10000]byte // of the last frame, translated and ported
	game := func(ported bool, each func(f frame, mem []byte) bool) error {
		prog := dos.Program{}
		if !ported {
			prog = dos.Program{Bind: gen.BindProg, Modules: gen.Modules}
		}
		m := load(t, prog, max(table, 0))
		m.Record, m.SkipIntro = options, table != withIntro
		if table == withOptions {
			m.Args = " /O"
		}
		r := rand.New(rand.NewPCG(3, uint64(table)))
		mem := make([]byte, len(m.Heap()))
		moved := table == withOptions // the menu frees memory in another order: a table after it is elsewhere
		var screen *image.Paletted
		m.OnFrame = func(m *dos.Machine) bool {
			play(m, r)
			copy(mem, m.Heap())
			for _, s := range scratch {
				clear(mem[s[0]:s[1]])
			}
			if moved = moved || table <= 0 && m.Table() != 0; moved {
				clear(mem)
			}
			var h maphash.Hash
			h.SetSeed(seed)
			h.Write(m.C.Mem[dos.Base+0x9D:][:dos.RecordSize])
			for i := range m.VGA.Planes {
				h.Write(m.VGA.Planes[i][:])
			}
			h.Write(m.VGA.DAC[:])
			if m.Frame%7 == 0 || table == withOptions { // what the card makes of it
				screen = m.VGA.Picture(screen)
				h.Write(screen.Pix)
				maphash.WriteComparable(&h, screen.Rect)
			}
			if ported {
				planes[1] = m.VGA.Planes
			} else if replay {
				planes[0] = m.VGA.Planes
			}
			return each(frame{maphash.Bytes(seed, mem), h.Sum64(), m.State()}, mem) && m.Frame < frames
		}
		return m.Run()
	}
	want := make(chan frame, 64)
	stop := make(chan struct{})
	defer close(stop)
	go game(false, func(f frame, _ []byte) bool {
		select {
		case want <- f:
			return true
		case <-stop:
			return false
		}
	})
	n := 0
	states := map[uint16]int{}
	defer func() { t.Log("frames in each state:", states) }()
	err := game(true, func(f frame, mem []byte) bool {
		if w := <-want; w != f {
			t.Errorf("frame %d differs: memory %v, picture %v", n, w.mem != f.mem, w.video != f.video)
			i, at := 0, []string{}
			replay = true
			game(false, func(_ frame, want []byte) bool {
				if i++; i <= n {
					return true
				}
				for a := range want {
					if want[a] != mem[a] && len(at) < 20 {
						at = append(at, fmt.Sprintf("%X: %02X, not %02X", a, mem[a], want[a]))
					}
				}
				return false
			})
			for p := range planes[0] {
				for a, want := range planes[0][p] {
					if got := planes[1][p][a]; got != want && len(at) < 20 {
						at = append(at, fmt.Sprintf("pixel %d,%d: %02X, not %02X", a%84*4+p, a/84-64, got, want))
					}
				}
			}
			t.Log("state", f.state, "not", w.state, at)
			return false
		}
		n++
		states[f.state]++
		return true
	})
	if !errors.Is(err, dos.ErrStopped) && !errors.Is(err, dos.ErrQuit) && table != withOptions {
		t.Fatal(err)
	}
}
