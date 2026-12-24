// Package sound does what the game's sound driver (SB16.SDR) does: it plays
// two four-channel modules, jingles that return to the music before them,
// and the game's effects on a music voice. The rules of the player are the
// driver's; the mix is the trilogy's: 48 kHz, two-point interpolation, music
// voices panned as on the Amiga and effects in the middle.
package sound

import (
	"encoding/binary"
	"fmt"
)

const (
	Rate = 48000
	// tick is the length of a player tick, 1/50 s.
	tick = Rate / 50
	// clock is the PAL Amiga's, which gives a period its frequency.
	clock = 3546895

	maxVolume = 64 << 8
)

type handler int

// What a voice does on the ticks between rows.
const (
	idle handler = iota
	arpeggio
	slide
	vibrato
	vibratoVolume
	volumeSlide
	retrigger
	cut
	delay
)

// source is the part of a voice that an effect replaces and gives back.
type source struct {
	pcm        []int8
	start, end int    // the loop, end 0 without one
	pos        uint64 // 32.32
	step       uint64
}

type voice struct {
	source
	effect  bool // a game effect owns the voice
	do      handler
	volume  int // 0 to maxVolume
	fine    int
	note    int // index into periods
	period  int
	offset  int // where a note starts in the sample
	arp     [2]uint64
	speed   int // of a slide
	target  int
	change  int // of the volume, per tick
	vibrato struct {
		phase        uint8
		speed, depth int
		on           bool
	}
	every, count uint8
	loop         int // row of E60
	loops        int // left, -1 outside a loop
}

type position struct {
	slot  int
	order int
	row   int // in cells/4
	speed uint8
}

// Driver is the sound driver. Its methods are the driver's functions.
type Driver struct {
	modules [2]*module
	voices  [4]voice
	saved   source // of the voice that an effect took

	at, back position // where the music is, and where a jingle returns
	started  bool
	paused   bool // by function 2
	halted   bool // by a speed of 0
	volume   int  // of the music, 0 to 256

	// Silent, if set, tells whether the music is not heard, a jingle or
	// not. It goes on all the same.
	Silent func(jingle bool) bool

	jingle bool
	ending bool // the jingle returns at the next row
	ended  bool // the game has not been told yet

	tick      uint8 // counts down to the next row
	left      int   // frames to the next tick
	brk       int   // row to go on at in the next pattern, plus 1
	jumpRow   int   // of a pattern loop, -1 without one
	delayRows uint8
}

// New is a driver as function 0 leaves it.
func New() *Driver {
	d := &Driver{volume: 256, jumpRow: -1, left: tick}
	d.at.speed, d.back.speed, d.tick = 6, 6, 1
	for i := range d.voices {
		d.voices[i].loops = -1
	}
	return d
}

// Load reads a module into slot 0 or 1 (function 4).
func (d *Driver) Load(slot int, data []byte) error {
	if slot < 0 || slot >= len(d.modules) {
		return fmt.Errorf("no module slot %d", slot)
	}
	m, err := decode(data)
	if err != nil {
		return err
	}
	d.modules[slot] = m
	d.jingle = false
	d.at = position{slot: slot, row: int(m.orders[0]) * 64, speed: 6}
	return nil
}

// Unload frees a slot (function 5).
func (d *Driver) Unload(slot int) {
	if slot >= 0 && slot < len(d.modules) {
		d.modules[slot] = nil
	}
}

// Start starts the player (function 1).
func (d *Driver) Start() {
	if d.started {
		return
	}
	d.started, d.paused, d.halted, d.ended = true, false, false, false
	d.brk, d.jumpRow, d.delayRows = 0, -1, 0
}

// Stop ends all sound (function 3).
func (d *Driver) Stop() {
	d.started = false
	d.silence()
}

// Pause holds the sound, or goes on with it (function 2).
func (d *Driver) Pause() {
	if d.started {
		d.paused = !d.paused
	}
}

// SetVolume sets the music's volume, 0 to 256 (function 0Ch).
func (d *Driver) SetVolume(v int) { d.volume = max(0, min(v, 256)) }

// Busy tells whether an effect plays on voice n, from 1 (function 12h).
func (d *Driver) Busy(n int) bool { return n >= 1 && n <= len(d.voices) && d.voices[n-1].effect }

// Halted tells whether the music has come to a stop by itself, with a speed
// of 0.
func (d *Driver) Halted() bool { return d.started && d.halted }

// Ended tells, once, that a jingle has reached its end (the callback of
// function 11h).
func (d *Driver) Ended() bool {
	e := d.ended
	d.ended = false
	return e
}

func (d *Driver) module(slot int) *module {
	if slot < 0 || slot >= len(d.modules) {
		return nil
	}
	return d.modules[slot]
}

// Play goes to a position of a module (function 8). While a jingle plays it
// only changes where the jingle returns.
func (d *Driver) Play(slot, order int) {
	m := d.module(slot)
	if m == nil {
		return
	}
	order &= 0x7F
	d.halted = false
	if d.started && d.jingle {
		d.back = position{slot, order, int(m.orders[order]) * 64, d.at.speed}
		return
	}
	d.jingle = false
	d.play(m, slot, order)
}

// Jingle plays a position of a module and returns to the music when the
// module jumps onto itself (function 0Ah).
func (d *Driver) Jingle(slot, order int) {
	m := d.module(slot)
	if m == nil {
		return
	}
	d.halted = false
	if !d.jingle {
		d.back = d.at
	}
	d.jingle = true
	d.play(m, slot, order&0x7F)
}

func (d *Driver) play(m *module, slot, order int) {
	d.at = position{slot, order, int(m.orders[order]) * 64, 6}
	d.brk, d.tick = 0, 1
}

func (d *Driver) silence() {
	for i := range d.voices {
		v := &d.voices[i]
		if !d.started {
			v.effect = false
		}
		if !v.effect {
			v.source, v.volume, v.offset, v.fine = source{}, 0, 0, 0
		}
	}
	d.brk = 0
}

// take gives voice n, from 1, to an effect.
func (d *Driver) take(n int) *voice {
	if n < 1 || n > len(d.voices) {
		return nil
	}
	v := &d.voices[n-1]
	if !v.effect {
		d.saved = v.source
	}
	v.effect = false
	return v
}

// Sample plays a module's sample as an effect; volume 0 is the sample's own
// (function 7).
func (d *Driver) Sample(n, slot, sample, note, volume int) {
	m := d.module(slot)
	if m == nil || sample < 1 || sample > len(m.samples) || note < 1 || note > notes {
		return
	}
	v := d.take(n)
	if v == nil {
		return
	}
	c := cell{note: uint8(note), sample: uint8(sample)}
	if volume != 0 {
		c.effect, c.param = 0xC, uint8(volume)
	}
	d.cell(v, m, c)
	v.effect = true
}

// Raw plays 8-bit signed samples as an effect (function 9).
func (d *Driver) Raw(n int, pcm []byte, note, volume int) {
	if note < 1 || note > notes {
		return
	}
	v := d.take(n)
	if v == nil {
		return
	}
	v.source = source{pcm: make([]int8, len(pcm)), step: step(int(periods[note-1]))}
	for i, b := range pcm {
		v.pcm[i] = int8(b)
	}
	v.fine, v.offset, v.do, v.vibrato.on = 0, 0, idle, false
	v.volume = min(volume, 64) << 8
	v.effect = true
}

func step(period int) uint64 {
	if period <= 0 {
		return 0
	}
	return uint64(clock) << 32 / uint64(period) / Rate
}

func periodAt(i int) int { return int(periods[max(0, min(i, len(periods)-1))]) }

// cell starts a note and its effect on a voice.
func (d *Driver) cell(v *voice, m *module, c cell) {
	if !v.effect && c.effect != 3 && c.effect != 5 {
		if c.sample > 0 {
			s := &m.samples[c.sample-1]
			v.pcm, v.start, v.end = s.pcm, s.start, s.end
			v.volume, v.fine, v.offset = s.volume<<8, s.fine, 0
		}
		if c.note > 0 {
			v.note = int(c.note) - 1 + v.fine
			v.period = periodAt(v.note)
			v.step = step(v.period)
			v.pos = uint64(v.offset) << 32
			v.vibrato.phase = 0
		}
	}
	if !v.effect && v.vibrato.on {
		v.vibrato.on = false
		v.step = step(v.period)
	}
	v.do = idle
	p := int(c.param)
	if v.effect { // only what steers the song
		switch c.effect {
		case 0xB, 0xD, 0xF:
		case 0xE:
			if p>>4 != 6 && p>>4 != 0xE {
				return
			}
		default:
			return
		}
	}
	switch c.effect {
	case 0:
		if p != 0 {
			v.arp = [2]uint64{step(periodAt(v.note + p>>4)), step(periodAt(v.note + p&15))}
			v.do = arpeggio
		}
	case 1:
		v.target, v.speed, v.do = 113, -p, slide
	case 2:
		v.target, v.speed, v.do = 856, p, slide
	case 3:
		if p != 0 {
			v.speed = p
		}
		if c.note > 0 {
			v.note = int(c.note) - 1 + v.fine
			v.target = periodAt(v.note)
			if c.sample > 0 {
				v.volume = m.samples[c.sample-1].volume << 8
			}
		}
		if v.speed < 0 {
			v.speed = -v.speed
		}
		if v.period >= v.target {
			v.speed = -v.speed
		}
		v.do = slide
	case 4:
		if p>>4 != 0 {
			v.vibrato.speed = p >> 4 << 2
		}
		if p&15 != 0 {
			v.vibrato.depth = p & 15
		}
		v.vibrato.on, v.do = true, vibrato
	case 6, 0xA:
		v.do = volumeSlide
		if c.effect == 6 {
			v.do = vibratoVolume
		}
		if p>>4 != 0 {
			v.change = p >> 4 << 8
		} else {
			v.change = -p << 8
		}
	case 9:
		v.offset = p << 8
		if c.sample > 0 {
			end := len(v.pcm)
			if v.end > 0 {
				end = v.end
			}
			v.pos = uint64(min(v.offset, end)) << 32
		}
	case 0xB:
		d.jump(p)
	case 0xC:
		v.volume = min(p, 64) << 8
	case 0xD:
		d.brk = p + 1
	case 0xE:
		d.extended(v, p>>4, p&15)
	case 0xF:
		if p == 0 {
			d.halted = true
			p = 1
		}
		d.at.speed, d.tick = uint8(p), uint8(p)
	}
}

func (d *Driver) jump(order int) {
	switch {
	case d.brk != 0:
	case d.jingle && order == d.at.order:
		d.ending, d.ended = true, true
	default:
		d.at.order = order - 1
		d.brk = 1
	}
}

func (d *Driver) extended(v *voice, effect, p int) {
	switch effect {
	case 1:
		v.target, v.speed = 113, -p
		v.slide()
	case 2:
		v.target, v.speed = 856, p
		v.slide()
	case 6:
		if p == 0 {
			v.loop = d.at.row
			return
		}
		if v.loops < 0 {
			v.loops = p
		}
		if v.loops--; v.loops >= 0 {
			d.jumpRow = v.loop
		}
	case 9:
		v.every, v.count, v.do = uint8(p), uint8(p), retrigger
	case 0xA:
		v.change = p << 8
		v.slideVolume()
	case 0xB:
		v.change = -p << 8
		v.slideVolume()
	case 0xC:
		v.count, v.do = uint8(p), cut
	case 0xD:
		v.count, v.do = uint8(p), delay
	case 0xE:
		d.delayRows = uint8(p)
	}
}

func (v *voice) slide() {
	if v.target == 0 {
		return
	}
	p := (v.period + v.speed) & 0xFFFF // the driver has no sign: below 0 is a very low note
	if v.speed < 0 {
		p = max(p, v.target)
	} else {
		p = min(p, v.target)
	}
	v.period, v.step = p, step(p)
	v.arp = [2]uint64{v.step, v.step}
}

func (v *voice) slideVolume() { v.volume = max(0, min(v.volume+v.change, maxVolume)) }

var sine = [32]int{0, 24, 49, 74, 97, 120, 141, 161, 180, 197, 212, 224, 235, 244, 250, 253,
	255, 253, 250, 244, 235, 224, 212, 197, 180, 161, 141, 120, 97, 74, 49, 24}

func (v *voice) wave() {
	b := &v.vibrato
	b.phase += uint8(b.speed)
	p := sine[b.phase>>2&31] * b.depth >> 7
	if b.phase&0x80 != 0 {
		p = -p
	}
	v.step = step(v.period + p)
}

// between is a voice's tick between rows.
func (v *voice) between() {
	switch v.do {
	case arpeggio:
		v.step, v.arp[0], v.arp[1] = v.arp[1], v.step, v.arp[0]
	case slide:
		v.slide()
	case vibrato:
		v.wave()
	case vibratoVolume:
		v.wave()
		v.slideVolume()
	case volumeSlide:
		v.slideVolume()
	case retrigger:
		if v.count--; v.count == 0 {
			v.count, v.pos = v.every, 0
		}
	case cut:
		if v.count--; v.count == 0 {
			v.step, v.do = 0, idle
		}
	case delay:
		if v.count--; v.count == 0 {
			v.do = idle
		}
	}
}

func (d *Driver) nextTick() {
	if d.halted {
		return
	}
	if d.tick--; d.tick != 0 {
		for i := range d.voices {
			d.voices[i].between()
		}
		return
	}
	d.tick = d.at.speed
	if d.ending {
		d.ending, d.jingle = false, false
		d.at = d.back
		d.silence()
	}
	d.nextRow()
}

func (d *Driver) nextRow() {
	if d.delayRows != 0 {
		d.delayRows--
		return
	}
	m := d.modules[d.at.slot]
	if m == nil {
		return
	}
	row := m.cells[d.at.row*4:]
	for i := range d.voices {
		d.cell(&d.voices[i], m, row[i])
	}
	if d.jumpRow >= 0 {
		d.at.row, d.jumpRow = d.jumpRow, -1
		return
	}
	d.at.row++
	if d.brk == 0 && d.at.row%64 != 0 {
		return
	}
	d.at.order++
	if d.at.order >= m.length {
		d.at.order = m.restart
	}
	d.at.row = int(m.orders[d.at.order])*64 + min(max(d.brk-1, 0), 63)
	d.brk = 0
}

// Render gives the next n stereo frames, 16-bit little-endian.
func (d *Driver) Render(n int) []byte {
	out := make([]byte, 4*n)
	if !d.started || d.paused {
		return out
	}
	volume := d.heard()
	for i := range n {
		if d.left == 0 {
			d.left = tick
			d.nextTick()
			volume = d.heard()
		}
		d.left--
		var left, right int
		for k := range d.voices {
			v := &d.voices[k]
			effect := v.effect
			s := d.next(v)
			switch {
			case effect:
				left += s
				right += s
			case k == 0 || k == 3:
				left += s * volume >> 8
			default:
				right += s * volume >> 8
			}
		}
		binary.LittleEndian.PutUint16(out[4*i:], uint16(clip(left)))
		binary.LittleEndian.PutUint16(out[4*i+2:], uint16(clip(right)))
	}
	return out
}

// heard is the music's volume as it is mixed.
func (d *Driver) heard() int {
	if d.Silent != nil && d.Silent(d.jingle) {
		return 0
	}
	return d.volume
}

func clip(v int) int16 { return int16(max(-32768, min(v, 32767))) }

// next is the voice's next sample, at its volume.
func (d *Driver) next(v *voice) int {
	end := len(v.pcm)
	if v.end > 0 {
		end = v.end
	}
	at := int(v.pos >> 32)
	if at >= end {
		switch {
		case v.effect: // the music gets its voice back, silent until a note
			v.source, v.volume, v.effect = d.saved, 0, false
			return 0
		case v.end == 0:
			return 0
		}
		at = v.start + (at-v.start)%(v.end-v.start)
		v.pos = uint64(at)<<32 | v.pos&0xFFFFFFFF
	}
	if v.do == delay {
		return 0
	}
	a, b := int(v.pcm[at]), 0
	switch {
	case at+1 < end:
		b = int(v.pcm[at+1])
	case v.end > 0:
		b = int(v.pcm[v.start])
	}
	s := (a<<16 + (b-a)*int(v.pos>>16&0xFFFF)) * (v.volume >> 8) >> 16
	v.pos += v.step
	return s
}

// InJingle tells whether a jingle plays.
func (d *Driver) InJingle() bool { return d.jingle }

// Position is the module's slot and order that play, and whether as a jingle.
func (d *Driver) Position() (slot, order int, jingle bool) { return d.at.slot, d.at.order, d.jingle }

// Volume is the music's, 0 to 256.
func (d *Driver) Volume() int { return d.volume }
