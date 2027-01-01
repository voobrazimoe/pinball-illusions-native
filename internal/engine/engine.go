// Package engine is the frame-by-frame contract the native hosts drive:
// actions and keys in, RGBA frames out, at the game's own rate.
package engine

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/headphones"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/overlay"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/sound"
)

const (
	TableCount = 4
	SampleRate = sound.Rate

	// recordFile holds the options and high scores, as the game keeps them.
	recordFile = "illusion.cfg"

	// host modes (hostabi, PF_MODE_*)
	modeStartup  = 0
	modeSelector = 1
	modeOptions  = 3
	modeAttract  = 4
	modePlaying  = 5
	modePaused   = 6
	modeQuestion = 7 // whether to leave
	modeName     = 9 // a high score's name is typed
	modeQuit     = 11
)

// DOS make codes. The tables read Shift, Ctrl and Alt for the flippers,
// Enter for the plunger and Space for a nudge.
const (
	keyEnter    = 0x1C
	keyJoin     = 0x9C // Enter of the number pad
	keyLeft     = 0x2A
	keyRight    = 0x36
	keyCtrl     = 0x1D
	keyCapsLock = 0x3A
	keySpace    = 0x39
	keyF1       = 0x3B
	keyF9       = 0x43
	keyF10      = 0x44
	keyEsc      = 0x01
	lastCode    = 0x58 // F12, the last key of a PC keyboard

	cursorUp, cursorLeft, cursorRight, cursorDown = 0x48, 0x4B, 0x4D, 0x50
)

// pulse is how many frames a key from Key stays down.
const pulse = 8

// Start is where the program starts.
type Start struct {
	Table   int  // 1 to 4: this table; 0: the intro, then the menu
	NoIntro bool // the menu
	Options bool // the options screen, then the menu
}

// Engine is the running program. It is a hostabi.Core.
type Engine struct {
	prog dos.Program
	data string

	m     *dos.Machine
	audio *dos.Audio
	useCD bool

	music         music.Mode
	headphones    headphones.Mixer // the softer stereo
	crt           uint32
	crtSupported  bool
	turn          hostabi.Turn // for a monitor on its side
	turnSupported bool
	uprightView   bool // fullTable before the picture was turned
	fullTable     bool
	matrixTop     bool // the display above the scrolling table,
	wholeBottom   bool // and below the whole one
	tallHost      bool
	notice        overlay.Notice
	noticeFrame   *image.RGBA

	state  string // folder of settings.ini and the record, or empty
	record []byte
	from   Start
	run    chan bool  // true: run one frame; false: stop
	done   chan error // the end of a frame, nil, or of the program
	ended  bool
	failed error

	due       float64 // host clock in ns at which the next frame is due
	ticks     uint64
	samples   float64 // of sound, not yet rendered
	now       int64
	suspended bool
	pulses    map[uint8]int
	held      [len(actionKeys)]bool // by the hosts' SetAction
	pad       pad
	pcm       []byte
	keep      keep

	picture *image.Paletted
	img     *image.RGBA
	intro   *blend // of the Amiga's intro, while it runs
}

var _ hostabi.Core = (*Engine)(nil)

// Load starts the unpacked game in data on host clock ns. With useCD, CD
// tracks play where the CD version has them and there are any.
func Load(prog dos.Program, data string, from Start, useCD bool, ns int64) (*Engine, error) {
	e := &Engine{prog: prog, data: data, useCD: useCD, pulses: map[uint8]int{}}
	return e, e.launch(from, ns)
}

// LoadCore starts the game for a host: settings, options and high scores are
// kept in the folder state.
func LoadCore(prog dos.Program, data, state string, from Start, ns int64) (*Engine, error) {
	record, err := os.ReadFile(filepath.Join(state, recordFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if record, err = checkRecord(record); err != nil { // start with a new one, but keep it
		file := filepath.Join(state, recordFile)
		fmt.Fprintf(os.Stderr, "%s is damaged: %v\n", file, err)
		if err := os.Rename(file, file+".damaged"); err != nil {
			fmt.Fprintln(os.Stderr, "Could not keep it:", err)
		}
	}
	e := &Engine{prog: prog, data: data, state: state, record: record, pulses: map[uint8]int{}}
	if err := e.readSettings(); err != nil {
		return nil, err
	}
	e.fromLauncher()
	if e.restore(ns) {
		return e, nil
	}
	return e, e.launch(from, ns)
}

// save keeps the options and high scores.
func (e *Engine) save(record []byte) {
	e.record = record
	if e.state == "" {
		return
	}
	if err := settings.SaveFile(e.state, recordFile, record); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save the options and high scores:", err)
	}
	if err := e.toLauncher(); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save settings.ini:", err)
	}
}

// launch starts the program anew.
func (e *Engine) launch(from Start, ns int64) error {
	m, err := dos.Load(e.data, e.prog, from.Table)
	if err != nil {
		return err
	}
	audio, err := m.NewAudio(e.useCD)
	if err != nil {
		return err
	}
	e.stop()
	m.Record, m.Save = e.record, e.save
	m.SkipIntro = from.NoIntro || from.Options
	if from.Options {
		m.Args = " /O"
	}
	e.from, e.m, e.audio, e.ended = from, m, audio, false
	clear(e.pulses)
	e.keep = keep{}
	m.AtRest(e.atRest)
	audio.Mode = e.music
	m.AddSettings(e.optionRows)
	run, done := make(chan bool), make(chan error)
	e.run, e.done = run, done
	m.OnDrawn = func(*dos.Machine) bool {
		done <- nil
		return <-run
	}
	go func() { done <- m.Run() }()
	e.wait()
	e.due, e.now = float64(ns)+e.frame(), ns
	e.render()
	return nil
}

// wait lets the program reach the end of its frame. When it has ended, what
// comes next starts: the menu after a table or the options, or nothing.
func (e *Engine) wait() {
	err := <-e.done
	if err == nil {
		return
	}
	e.ended = true
	switch {
	case errors.Is(err, dos.ErrStopped):
	case errors.Is(err, dos.ErrQuit) && !e.from.Options:
	case errors.Is(err, dos.ErrLeft) || e.from.Options && e.m.Screen() == dos.Options:
		if err := e.launch(Start{NoIntro: true}, e.now); err != nil {
			e.failed = err
		}
	case errors.Is(err, dos.ErrQuit):
	default:
		e.failed = fmt.Errorf("frame %d: %w", e.m.Frame, err)
		fmt.Fprintln(os.Stderr, "The game stopped at", e.failed)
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

// frame is how long the current frame is, in ns: the intro and the modes other
// than the default one run at the VGA's 60 Hz, the rest at its 70.
func (e *Engine) frame() float64 {
	switch rate := e.m.Refresh(); rate {
	case 60:
		return 1e9 / 59.94
	case 70:
		return 1e9 / 70.086
	default: // the Amiga's intro
		return 1e9 / float64(rate)
	}
}

func (e *Engine) step() {
	for k, n := range e.pulses {
		if n--; n > 0 {
			e.pulses[k] = n
			continue
		}
		delete(e.pulses, k)
		e.setKey(k, false)
	}
	length := e.frame()
	e.due += length
	e.samples += length * SampleRate / 1e9
	e.run <- true
	e.wait()
	e.ticks++
	e.keep.steps++
	n := int(e.samples)
	e.pcm = append(e.pcm, e.audio.Render(n)...)
	e.samples -= float64(n)
}

// Advance runs the frames due at ns and hands their sound to sink.
func (e *Engine) Advance(ns int64, sink func([]byte) error) error {
	if e.suspended {
		e.due += float64(ns - e.now)
		e.now = ns
		return nil
	}
	e.now = ns
	if late := float64(ns) - 8*e.frame(); e.due < late { // after a stall, don't race to catch up
		e.due = late
	}
	e.pcm = e.pcm[:0]
	stepped := false
	for e.due <= float64(ns) && !e.ended {
		e.step()
		stepped = true
	}
	if !stepped {
		return nil
	}
	e.render()
	e.headphones.Process(e.pcm)
	if sink != nil && len(e.pcm) > 0 {
		return sink(e.pcm)
	}
	return nil
}

// Next is the host clock at which the next frame is surely due, for hosts that
// sleep until it.
func (e *Engine) Next() int64 { return int64(e.due) + 1 }

func (e *Engine) render() {
	if p := e.m.Picture(); p != nil {
		if e.intro == nil {
			e.intro = &blend{}
		}
		e.intro.change(p, int64(e.due-e.frame()))
		return
	}
	e.intro = nil
	switch table := e.m.Screen() == dos.Table; {
	case table && e.wholeTable():
		x, y := e.m.Shake()
		e.picture = e.m.VGA.FullTable(e.picture, e.wholeBottom, x, y)
	case table && e.matrixTop:
		e.picture = e.m.VGA.PictureSwapped(e.picture)
	default:
		e.picture = e.m.VGA.Picture(e.picture)
	}
	if e.img == nil || e.img.Rect != e.picture.Rect {
		e.img = image.NewRGBA(e.picture.Rect)
	}
	var colors [256]uint32
	for i, c := range e.picture.Palette {
		r, g, b, _ := c.RGBA()
		colors[i] = r&0xFF | g&0xFF<<8 | b&0xFF<<16 | 0xFF<<24
	}
	to := e.img.Pix
	for _, p := range e.picture.Pix {
		binary.LittleEndian.PutUint32(to, colors[p])
		to = to[4:]
	}
}

// Shape is the size, in square pixels, that a frame is shown in. The tables'
// pixels are square in every mode; the other screens are drawn for the shape
// a 4:3 monitor gives them. hosts/macos/game.h has the same.
func Shape(p image.Point) image.Point {
	switch {
	case p == image.Pt(320, 400): // the logos in the intro, two lines for one
		p.Y = 240
	case p == image.Pt(640, 240): // the Amiga's intro, with half the lines
		p.Y = 480
	case p.Y == 290: // the intro, 290 of 480 lines, here not doubled
		p.Y = 145
	case p.Y == 224: // the menu, 448 lines where 400 fill the monitor
		p.Y = 269
	case p.Y == 200, p.Y == 400:
		p.Y = p.Y * 6 / 5
	}
	return p
}

// Frame is the last frame; the next Advance reuses it.
func (e *Engine) Frame() *image.RGBA {
	img := e.img
	if e.intro != nil {
		img = e.intro.frame(e.now)
	}
	return e.notice.Over(&e.noticeFrame, img, e.now)
}

func (e *Engine) State() hostabi.State {
	s := hostabi.State{Tick: e.ticks, Suspended: e.suspended, Mode: modeStartup, MouseActive: e.mousePlunger(), Gamepad: e.pad.connected}
	if e.crtSupported {
		s.CRT = e.crt
	}
	if e.ended {
		s.Mode, s.Done = modeQuit, true
		return s
	}
	switch e.m.Screen() {
	case dos.Options:
		s.Mode = modeOptions
	case dos.Menu:
		if e.m.Choosing() { // else the title and the credits
			s.Mode, s.Table = modeSelector, uint32(e.m.Tables()) // for the app's buttons
		}
	case dos.Table:
		s.Table = uint32(e.m.Table() - 1)
		switch state := e.m.State(); {
		case state == dos.StateSetup:
		case e.m.Asking():
			s.Mode = modeQuestion
		case e.m.Paused():
			s.Mode = modePaused
		case state == dos.StateAttract:
			s.Mode = modeAttract
		case state == dos.StateName:
			s.Mode = modeName
		default:
			s.Mode = modePlaying
		}
	}
	return s
}

// Err is why the program ended by itself, if it did.
func (e *Engine) Err() error { return e.failed }

// Close ends the program. A suspended game stays for the next launch: the
// system closes an app that is in the background. A running one is over.
func (e *Engine) Close() error {
	if !e.suspended {
		e.forget()
	}
	e.stop()
	return nil
}

// Suspend stops the clock while the app is in the background. A ball in play
// waits in the pause then.
func (e *Engine) Suspend() error {
	if e.suspended {
		return nil
	}
	e.suspended = true
	e.held = [len(actionKeys)]bool{}
	e.releasePad()
	if e.ended {
		return nil
	}
	if e.m.Screen() == dos.Table {
		for _, k := range []uint8{keyLeft, keyRight, keyEnter, keySpace} {
			e.setKey(k, false)
		}
		if e.m.State() == dos.StatePlay && !e.m.Paused() && !e.m.Asking() {
			e.press(keyP)
		}
	}
	e.keepGame()
	return nil
}

func (e *Engine) Resume(ns int64) error {
	e.due += float64(ns - e.now)
	e.now, e.suspended = ns, false
	e.forget() // the game goes on here
	return nil
}
