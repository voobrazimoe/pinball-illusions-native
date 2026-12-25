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
	"runtime/debug"
	"strings"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"

	"pinballillusions/internal/port"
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
	selectorCount                                         = 0x800

	entry     = 0x2A3
	intro     = 0x335 // the call of the intro, before that of the table menu
	tableLeft = 0x34F // after the call that plays a table
	frameWait = 0x298BC
	drawn     = 0x298EE // after it: balls, flippers and lamps are drawn
	retrace   = 0x6E26  // the intro's wait for it
	fadeFrame = 0x3D372 // the same, while a table is faded
	menuWait  = 0x25C6  // in the menu's wait for the frame callback

	clock = 4200 // units of Machine.time in a second

	// variables
	frameDone  = 0xBAD1 // set by the frame callback
	keyState   = 0xD984 // by scancode, extended ones 80h higher
	keyToggles = 0xDA84
	lastKey    = 0xA016
	lastKey2   = 0xCC2F
	noKey      = 0xA2C7
	menuFrames = 0x1548
	menuKeys   = 0x340A // the menu's keyboard interrupt
	tableKeys  = 0xA076 // a table's
	tableIndex = 0xCC22 // the table that is played, from 0
	menuCount  = 0x1903 // of keys, a byte
	menuQueue  = 0x1906 // the last 16 of them
	menuLast   = 0x1538 // the last four
	gameState  = 0xCBCC
	fields     = 0x14   // points to the tables' other variables
	canJoin    = 0xD30  // of those: set until the first ball is over
	laneBall   = 0x2906 // of those: points to the number of the ball at the plunger, or 0
)

// RecordSize is the size of the record with the options and high scores: a byte
// each for balls, angle, scrolling, multiball, tilt and resolution, the BIOS
// mode for that, and 50 bytes for each table's scores.
const RecordSize = 0x200

// States of the game, the rows of its state table at BAD6h that are known.
const (
	StateSetup   = 0
	StateAttract = 1
	StateName    = 3 // a high score's name is typed
	StatePlay    = 4
	StateServe   = 6 // the ball waits at the plunger
	StateLost    = 7
	StateAgain   = 8 // an extra ball waits there
)

// Program is the translation of the original (tools/x86go.py), to check
// internal/port against. Without one, internal/port runs.
type Program struct {
	Bind    func(*x86.CPU)           // registers the main program
	Modules []func(*x86.CPU, uint32) // registers a table module at its address
}

const tableCount = 4

// How a run ends.
var (
	ErrStopped = errors.New("stopped")            // OnFrame asked for it
	ErrQuit    = errors.New("the player quit")    // in the menu or the options
	ErrLeft    = errors.New("the table was left") // only without the menu
)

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
	// OnDrawn is the same, but once the program has drawn, right after the
	// retrace, what it worked out in the frame: what a monitor shows next.
	// Input that comes here is in the next picture; with OnFrame it is in the
	// one after that. The intro and the menu are shown when their wait begins.
	OnDrawn func(*Machine) bool
	undrawn bool
	// Args is the command line: " /O" shows the options before the intro,
	// " /R" sets all of them back and clears the high scores.
	Args string
	// Record is the options and high scores that were saved, or empty, and
	// Save gets them when the game saves them.
	Record []byte
	Save   func([]byte)
	// SkipIntro goes to the menu as if a key were pressed in the intro.
	SkipIntro bool

	prog      Program
	game      *port.Game // nil for the translation alone
	dir       string
	table     int
	heap      uint32
	free      []block           // freed, below the heap's end
	sizes     map[uint32]uint32 // of the blocks in use
	selectors [selectorCount]bool
	vectors   map[byte]far
	scancode  uint8    // of port 60h
	typed     []uint16 // keys for int 16h: scancode, character
	time      int      // in 1/clock seconds
	started   int      // when the sound driver was
	callbacks map[uint32]far
	timer     bool
	code16    []uint32 // where the game's 16-bit code is, from Base
	driver    uint32   // and the sound driver
	audio     *Audio   // nil for a silent machine
}

// Load reads the unpacked game in dir and prepares table (1 to 4), or for 0
// the intro and the table menu.
func Load(dir string, prog Program, table int) (*Machine, error) {
	if table < 0 || table > tableCount {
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
		heap: heap, sizes: map[uint32]uint32{},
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
	m.VGA.Text = c.Mem[0xB8000:][:vga.TextSize]
	binary.LittleEndian.PutUint16(c.Mem[0x463:], 0x3D4) // BIOS: a color card
	binary.LittleEndian.PutUint16(c.Mem[0x485:], 8)     // with a font 8 lines high
	c.Int, c.In, c.Out, c.Hook = m.interrupt, m.in, m.out, m.hook
	c.Funcs = map[uint32]func(){}
	if prog.Bind != nil {
		prog.Bind(c)
	} else {
		m.game = port.Install(c, Base)
	}
	return m, nil
}

// AddSettings has the options screen show the host's settings too.
func (m *Machine) AddSettings(rows func() []port.Setting) {
	if m.game != nil {
		m.game.Settings = rows
	}
}

// Run runs the program until OnFrame or the program ends it.
func (m *Machine) Run() (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case exit:
			err = r.err
		default: // a bug; the host can tell the player and end in order
			fmt.Fprintf(os.Stderr, "%v\n%s", r, debug.Stack())
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	m.C.Call(entry)
	return errors.New("the program returned")
}

func (m *Machine) stop(format string, a ...any) { panic(exit{fmt.Errorf(format, a...)}) }

func (m *Machine) hook(addr uint32) bool {
	c := m.C
	switch addr {
	case intro:
		if m.table == 0 {
			if m.SkipIntro {
				m.scancode = 0x39
			}
			return false
		}
		if m.audio != nil { // else the intro does this
			for i, start := range m.disc() {
				m.put32(cdTracks+4*uint32(i+1), cdaudio.RedBook(start))
			}
		}
		c.SetAL(uint8(m.table - 1))
		return true
	case tableLeft:
		if m.table != 0 { // the menu needs what the intro loaded
			panic(exit{ErrLeft})
		}
	case retrace, fadeFrame:
		m.endFrame()
	case menuWait:
		for m.get32(menuFrames) == c.EAX {
			m.endFrame()
		}
		if m.audio != nil {
			m.audio.menuFrame(m)
		}
	case startTrack:
		return m.audio != nil && m.audio.first(m)
	case musicFrame:
		if m.audio != nil {
			m.audio.frame(m)
		}
	case frameWait:
		for c.Mem[Base+frameDone] != 0xFF {
			m.showDrawn()
			m.nextFrame()
			m.undrawn = true
		}
	case drawn:
		m.showDrawn()
	}
	return false
}

// endFrame ends a frame of the intro or the menu. Their picture is complete
// when the wait begins; the menu's callback already changes part of the
// screen for the next one.
func (m *Machine) endFrame() {
	m.undrawn = true
	m.showDrawn()
	m.nextFrame()
}

// showDrawn calls OnDrawn if the frame's picture has not been shown.
func (m *Machine) showDrawn() {
	if m.undrawn && m.OnDrawn != nil && !m.OnDrawn(m) {
		panic(exit{ErrStopped})
	}
	m.undrawn = false
}

// nextFrame ends the frame and runs the two callbacks that the sound driver's
// timer runs once per video frame.
func (m *Machine) nextFrame() {
	if m.OnFrame != nil && !m.OnFrame(m) {
		panic(exit{ErrStopped})
	}
	m.time += clock / m.VGA.Refresh()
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

// Key does what the keyboard interrupt of a table (A076h) or of the menu does
// with a key. Extended keys have bit 7 set.
func (m *Machine) Key(code uint8, down bool) {
	mem := m.C.Mem[Base:]
	m.scancode = code & 0x7F
	if !down {
		m.scancode |= 0x80
	}
	if m.VGA.Mode() == vga.TextMode {
		if down {
			char := map[uint8]uint16{0x01: 0x1B, 0x1C: '\r', 0x39: ' '}[code]
			m.typed = append(m.typed, uint16(code&0x7F)<<8|char)
		}
		return
	}
	if m.vectors[1].off == menuKeys {
		if down {
			mem[menuQueue+int(mem[menuCount]&15)] = code & 0x7F
			mem[menuCount]++
			copy(mem[menuLast+1:menuLast+4], mem[menuLast:])
			mem[menuLast] = code & 0x7F
		}
		return
	}
	if !down {
		mem[keyState+int(code)], mem[noKey] = 0, 0xFF
		return
	}
	mem[keyState+int(code)], mem[noKey] = 0xFF, 0
	mem[keyToggles+int(code)] ^= 0xFF
	mem[lastKey], mem[lastKey2] = code&0x7F, code&0x7F
}

// Screen is what the program shows.
type Screen int

const (
	Intro Screen = iota
	Options
	Menu
	Table
)

func (m *Machine) Screen() Screen {
	switch off := m.vectors[1].off; {
	case m.VGA.Mode() == vga.TextMode:
		return Options
	case off == menuKeys:
		return Menu
	case off == tableKeys:
		return Table
	}
	return Intro
}

// Table is the table on the screen, 1 to 4, or 0.
func (m *Machine) Table() int {
	if m.Screen() != Table {
		return 0
	}
	return int(m.get16(tableIndex)) + 1
}

// State is the state a table is in.
func (m *Machine) State() uint16 { return m.get16(gameState) }

// Waiting tells whether a ball is at the plunger of a table.
func (m *Machine) Waiting() bool {
	lane := m.get32(m.get32(fields) + laneBall)
	return m.C.Mem[Base+lane] != 0
}

// Paused tells whether a table is paused, and Asking whether it asks if the
// player really wants to leave.
func (m *Machine) Paused() bool { return m.game != nil && m.game.Paused }
func (m *Machine) Asking() bool { return m.game != nil && m.game.Asking }

// Choosing tells whether the menu shows the tables, not the title or credits.
func (m *Machine) Choosing() bool { return m.game == nil || m.game.Choosing() }

// Joining tells whether a table waits for a game to start, or for the first
// ball's launch, when more players can still join.
func (m *Machine) Joining() bool {
	switch m.State() {
	case StateAttract:
		return true
	case StateServe:
		return m.C.Mem[Base+m.get32(fields)+canJoin] != 0
	}
	return false
}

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
	case port == 0x60:
		return m.scancode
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
