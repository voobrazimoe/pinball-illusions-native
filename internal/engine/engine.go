// Package engine is the frame-by-frame contract the native hosts drive:
// actions and keys in, RGBA frames out, at the game's own rate. It runs one
// of the four tables on the program it is given.
package engine

import (
	"errors"
	"fmt"
	"image"
	"os"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/sound"
)

const (
	TableCount = 4
	// TickHz is the refresh of the 350-line mode; the original's sound
	// driver runs the game once per refresh.
	TickHz     = 70.086
	SampleRate = sound.Rate

	// host modes (hostabi, PF_MODE_*)
	modeStartup = 0
	modeAttract = 4
	modePlaying = 5
	modeQuit    = 11
)

// DOS make codes. The game reads Shift, Ctrl and Alt for the flippers,
// Enter for the plunger and Space for a nudge.
const (
	keyTab   = 0x0F
	keyEnter = 0x1C
	keyLeft  = 0x2A
	keyRight = 0x36
	keySpace = 0x39
	keyF1    = 0x3B
	keyF9    = 0x43
	keyEsc   = 0x01
)

// pulse is how many frames a key from Key stays down.
const pulse = 8

// Engine is one running table. It is a hostabi.Core.
type Engine struct {
	prog  dos.Program
	data  string
	table int // 1 to 4

	m      *dos.Machine
	audio  *dos.Audio
	useCD  bool
	state  string    // folder of settings.ini, or empty
	run    chan bool // true: run one frame; false: stop
	done   chan bool // closed when the program has ended
	ended  bool
	failed error

	start     int64
	ticks     uint64
	samples   uint64
	now       int64
	suspended bool
	pulses    map[uint8]int
	pcm       []byte

	picture *image.Paletted
	img     *image.RGBA
}

var _ hostabi.Core = (*Engine)(nil)

// Load starts table (1 to 4) of the unpacked game in data on host clock ns.
// With useCD, CD tracks play where the CD version has them and there are any.
func Load(prog dos.Program, data string, table int, useCD bool, ns int64) (*Engine, error) {
	e := &Engine{prog: prog, data: data, useCD: useCD, pulses: map[uint8]int{}}
	return e, e.setTable(table, ns)
}

// LoadCore starts the first table for a host: settings are kept in the folder
// state.
func LoadCore(prog dos.Program, data, state string, ns int64) (*Engine, error) {
	keys, err := settings.ReadText(state)
	if err != nil {
		return nil, err
	}
	e, err := Load(prog, data, 1, keys[musicKey] != "mod", ns)
	if err != nil {
		return nil, err
	}
	e.state = state
	return e, nil
}

// musicKey is music=cd or music=mod in settings.ini.
const musicKey = "music"

func (e *Engine) toggleCD() {
	e.useCD = !e.useCD
	e.audio.SetCD(e.useCD)
	if e.state == "" {
		return
	}
	value := "mod"
	if e.useCD {
		value = "cd"
	}
	if err := settings.SetText(e.state, [2]string{musicKey, value}); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save settings.ini:", err)
	}
}

func (e *Engine) setTable(table int, ns int64) error {
	m, err := dos.Load(e.data, e.prog, table)
	if err != nil {
		return err
	}
	audio, err := m.NewAudio(e.useCD)
	if err != nil {
		return err
	}
	e.stop()
	e.table, e.m, e.audio, e.ended = table, m, audio, false
	clear(e.pulses)
	run, done := make(chan bool), make(chan bool)
	e.run, e.done = run, done
	m.OnFrame = func(*dos.Machine) bool {
		done <- true
		return <-run
	}
	go func() {
		defer close(done)
		if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
			e.failed = fmt.Errorf("frame %d: %w", m.Frame, err)
			fmt.Fprintln(os.Stderr, "The table stopped at", e.failed)
		}
	}()
	e.wait()
	e.start, e.ticks, e.samples, e.now = ns, 0, 0, ns
	e.render()
	return nil
}

// wait lets the program reach the end of its frame.
func (e *Engine) wait() {
	if _, ok := <-e.done; !ok {
		e.ended = true
	}
}

func (e *Engine) stop() {
	if e.m == nil {
		return
	}
	e.audio.Close()
	if e.ended {
		return
	}
	e.run <- false
	e.wait()
}

func (e *Engine) step() {
	for k, n := range e.pulses {
		if n--; n > 0 {
			e.pulses[k] = n
			continue
		}
		delete(e.pulses, k)
		e.m.Key(k, false)
	}
	e.run <- true
	e.wait()
	e.ticks++
	total := uint64(float64(e.ticks) * SampleRate / TickHz)
	e.pcm = append(e.pcm, e.audio.Render(int(total-e.samples))...)
	e.samples = total
}

// Advance runs the frames due at ns and hands their sound to sink.
func (e *Engine) Advance(ns int64, sink func([]byte) error) error {
	e.now = ns
	if e.suspended {
		e.start = ns - e.clock(e.ticks)
		return nil
	}
	due := uint64(max(0, float64(ns-e.start)*TickHz/1e9))
	if due > e.ticks+8 { // after a stall, don't race to catch up
		due = e.ticks + 8
		e.start = ns - e.clock(due)
	}
	e.pcm = e.pcm[:0]
	stepped := false
	for e.ticks < due && !e.ended {
		e.step()
		stepped = true
	}
	if !stepped {
		return nil
	}
	e.render()
	if sink != nil && len(e.pcm) > 0 {
		return sink(e.pcm)
	}
	return nil
}

func (e *Engine) clock(ticks uint64) int64 { return int64(float64(ticks) * 1e9 / TickHz) }

// Next is the host clock at which the next frame is surely due, for hosts that
// sleep until it.
func (e *Engine) Next() int64 { return e.start + e.clock(e.ticks+1) + 1 }

func (e *Engine) render() {
	e.picture = e.m.VGA.Picture(e.picture)
	if e.img == nil || e.img.Rect != e.picture.Rect {
		e.img = image.NewRGBA(e.picture.Rect)
	}
	var colors [256][4]byte
	for i, c := range e.picture.Palette {
		r, g, b, _ := c.RGBA()
		colors[i] = [4]byte{byte(r), byte(g), byte(b), 255}
	}
	for i, p := range e.picture.Pix {
		copy(e.img.Pix[4*i:4*i+4], colors[p][:])
	}
}

// Frame is the last frame; the next Advance reuses it.
func (e *Engine) Frame() *image.RGBA { return e.img }

func (e *Engine) State() hostabi.State {
	s := hostabi.State{Tick: e.ticks, Table: uint32(e.table - 1), Suspended: e.suspended, Mode: modePlaying}
	switch {
	case e.ended:
		s.Mode, s.Done = modeQuit, true
	case e.m.State() == dos.StateSetup:
		s.Mode = modeStartup
	case e.m.State() == dos.StateAttract:
		s.Mode = modeAttract
	}
	return s
}

// Err is why the program ended by itself, if it did.
func (e *Engine) Err() error { return e.failed }

func (e *Engine) Close() error { e.stop(); return nil }

func (e *Engine) Suspend() error {
	e.suspended = true
	if e.ended {
		return nil
	}
	for _, k := range []uint8{keyLeft, keyRight, keyEnter, keySpace} {
		e.m.Key(k, false)
	}
	return nil
}

func (e *Engine) Resume(ns int64) error {
	e.start, e.suspended = ns-e.clock(e.ticks), false
	return nil
}
