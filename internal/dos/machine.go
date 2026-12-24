// Package dos runs the program translated by tools/x86go.py: it loads the
// original's image and answers the DOS extender's services, the ports and
// the video card. It is the Go counterpart of tools/oracle.py and lays out
// memory the same way, so a frame here is a frame there, byte for byte.
package dos

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pinballillusions/internal/vga"
	"pinballillusions/internal/x86"
)

const (
	memSize = 0x4000000
	lowMem  = 0x20000  // the real-mode transfer buffer
	Base    = 0x200000 // the program's image; CS and DS start here
	stack   = 0x1F0000
	heap    = 0x400000

	selCode, selData, selFlat, selStack, selLow, selVideo = 0x08, 0x10, 0x18, 0x20, 0x28, 0x30
	firstSelector                                         = 0x48

	entry     = 0x2A3
	menu      = 0x335 // the call of the intro and the table menu
	frameWait = 0x298BC

	// variables
	frameDone  = 0xBAD1 // set by the frame callback
	keyState   = 0xD984 // by scancode, extended ones 80h higher
	keyToggles = 0xDA84
	lastKey    = 0xA016
	lastKey2   = 0xCC2F
	noKey      = 0xA2C7
	gameState  = 0xCBCC
)

// States of the game, the rows of its state table at BAD6h that are known.
const (
	StateSetup   = 0
	StateAttract = 1
)

// Program is what the translation offers.
type Program struct {
	Bind    func(*x86.CPU)           // registers the main program
	Modules []func(*x86.CPU, uint32) // registers a table module at its address
}

// ErrStopped is the end of a run that OnFrame asked for.
var ErrStopped = errors.New("stopped")

type exit struct{ err error }

type far struct {
	sel uint16
	off uint32
}

// Machine is one run of the program.
type Machine struct {
	C     *x86.CPU
	VGA   *vga.VGA
	Frame int
	// OnFrame runs at the end of every game frame; false ends the run.
	OnFrame func(*Machine) bool

	prog         Program
	dir          string
	table        int
	heap         uint32
	nextSelector uint16
	vectors      map[byte]far
	callbacks    map[uint32]far
	timer        bool
	audio        *Audio // nil for a silent machine
}

// Load reads the unpacked game in dir and prepares table (1 to 4).
func Load(dir string, prog Program, table int) (*Machine, error) {
	if table < 1 || table > len(prog.Modules) {
		return nil, fmt.Errorf("no table %d", table)
	}
	d, err := os.ReadFile(filepath.Join(dir, "ILLUSION.386"))
	if err != nil {
		return nil, err
	}
	const header = 0x24
	if len(d) < header {
		return nil, errors.New("ILLUSION.386 is too short")
	}
	size := int(binary.LittleEndian.Uint32(d[4:]))
	if size > heap-Base || len(d) < header+size {
		return nil, errors.New("ILLUSION.386 is damaged")
	}
	m := &Machine{C: x86.New(memSize), VGA: vga.New(), prog: prog, dir: dir, table: table,
		heap: heap, nextSelector: firstSelector,
		vectors: map[byte]far{}, callbacks: map[uint32]far{}}
	c := m.C
	copy(c.Mem[Base:], d[header:header+size])
	for r := d[header+size:]; len(r) >= 5; r = r[5:] {
		at := binary.LittleEndian.Uint32(r)
		if int(at)+2 > size {
			return nil, errors.New("ILLUSION.386 has a bad relocation")
		}
		binary.LittleEndian.PutUint16(c.Mem[Base+at:], selData)
	}
	c.Bases[selCode>>3], c.Bases[selData>>3], c.Bases[selLow>>3] = Base, Base, lowMem
	for i, a := range []uint32{0xA0000, 0xB0000, 0xB8000} {
		c.Bases[selVideo>>3+i] = a
	}
	c.Code = Base
	c.SetCS(selCode)
	c.SetDS(selData)
	c.SetES(selData)
	c.SetSS(selStack)
	c.ESP = stack
	c.Video = m.VGA
	c.Int, c.In, c.Out, c.Hook = m.interrupt, m.in, m.out, m.hook
	c.Funcs = map[uint32]func(){}
	prog.Bind(c)
	return m, nil
}

// Run runs the program until OnFrame or the program ends it.
func (m *Machine) Run() (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case exit:
			err = r.err
		default:
			panic(r)
		}
	}()
	m.C.Call(entry)
	return errors.New("the program returned")
}

func (m *Machine) stop(format string, a ...any) { panic(exit{fmt.Errorf(format, a...)}) }

func (m *Machine) hook(addr uint32) bool {
	c := m.C
	switch addr {
	case menu:
		c.SetAL(uint8(m.table - 1))
		if m.audio != nil {
			m.audio.tracks(m)
		}
		return true
	case startTrack:
		return m.audio != nil && m.audio.first(m)
	case musicFrame:
		if m.audio != nil {
			m.audio.frame(m)
		}
	case frameWait:
		for c.Mem[Base+frameDone] != 0xFF {
			m.endFrame()
		}
	}
	return false
}

// endFrame ends the frame and runs the two callbacks that the sound driver's
// timer runs once per video frame.
func (m *Machine) endFrame() {
	if m.OnFrame != nil && !m.OnFrame(m) {
		panic(exit{ErrStopped})
	}
	m.Frame++
	for _, f := range []uint32{0x0E, 0x0F} {
		if a, ok := m.callbacks[f]; ok {
			m.callback(a)
		}
	}
}

// callback calls a routine that the game gave the sound driver.
func (m *Machine) callback(f far) {
	m.C.Push(uint32(m.C.CS))
	m.C.Push(frameWait)
	m.C.Far(f.sel, f.off)
}

func (m *Machine) get16(a uint32) uint16    { return binary.LittleEndian.Uint16(m.C.Mem[Base+a:]) }
func (m *Machine) get32(a uint32) uint32    { return binary.LittleEndian.Uint32(m.C.Mem[Base+a:]) }
func (m *Machine) put16(a uint32, v uint16) { binary.LittleEndian.PutUint16(m.C.Mem[Base+a:], v) }
func (m *Machine) put32(a uint32, v uint32) { binary.LittleEndian.PutUint32(m.C.Mem[Base+a:], v) }

// Key does what the game's keyboard interrupt (A076h) does with a key.
// Extended keys have bit 7 set.
func (m *Machine) Key(code uint8, down bool) {
	mem := m.C.Mem[Base:]
	if !down {
		mem[keyState+int(code)], mem[noKey] = 0, 0xFF
		return
	}
	mem[keyState+int(code)], mem[noKey] = 0xFF, 0
	mem[keyToggles+int(code)] ^= 0xFF
	mem[lastKey], mem[lastKey2] = code&0x7F, code&0x7F
}

// State is the state the game is in.
func (m *Machine) State() uint16 { return m.get16(gameState) }

// Heap is the end of the memory in use, from Base.
func (m *Machine) Heap() []byte { return m.C.Mem[Base:m.heap] }

func (m *Machine) in(port uint16) uint8 {
	switch {
	case port == 0x40: // the timer, read after one frame
		m.timer = !m.timer
		n := uint16(-(1193180 / m.VGA.Refresh()) - 1)
		if m.timer {
			return uint8(n)
		}
		return uint8(n >> 8)
	case port >= 0x3C0 && port <= 0x3DF:
		return m.VGA.In(port)
	}
	return 0
}

func (m *Machine) out(port uint16, v uint8) {
	if port >= 0x3C0 && port <= 0x3DF {
		m.VGA.Out(port, v)
	}
}

// open reads a file of the archive by its DOS name.
func (m *Machine) open(name string) ([]byte, error) {
	name = strings.ToUpper(strings.ReplaceAll(name, `\`, "/"))
	return os.ReadFile(filepath.Join(m.dir, filepath.FromSlash(name)))
}
