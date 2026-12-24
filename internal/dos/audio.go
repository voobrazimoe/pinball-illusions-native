package dos

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"

	"pinballillusions/internal/sound"
)

const (
	// dataSectors is a length for the CD's data track; the game never asks.
	dataSectors = 20000

	cdTracks = 0x35F1B // Red Book start by track number, 4 bytes each

	// the music that the game asks for, a word each
	musicTrack = 0xF5BE // CD track, 0 for none
	musicKind  = 0xF5C2 // below 0 music, above 0 a jingle, 0 nothing
	musicOrder = 0xF5C6
	musicSlot  = 0xF5C8

	musicOptions = 0xCB97 // bit 0: the CD track repeats
	trackFrames  = 0x9DBD // game frames until the CD track repeats or ends
	afterTrack   = 0x9CE6 // order to play after the CD track, 0 to repeat it
	firstMusic   = 0xF470 // the table's record: ?, kind, order, slot, track, options

	startTrack = 0x9BE5 // the call that plays the table's first CD track
	musicFrame = 0x9DC7 // the music's part of a frame
)

// Audio is the sound card and the CD of a Machine. The CD version of the
// game plays CD tracks for the longer pieces and modules for the rest, but
// each of those pieces is in the modules too, so it can do without the CD.
type Audio struct {
	Driver *sound.Driver
	cd     *cdaudio.Player
	useCD  bool
	volume int // of the CD, 0 to 255

	// the last music that was not a jingle
	music struct {
		order, slot, track uint16
		options            uint8
		repeat             bool // the track plays over and over, not once
	}
	change bool // ask for it again
	again  bool // it was, for a track that repeats
}

// NewAudio gives m sound; without it, the game runs as in tools/oracle.py.
// CD tracks come from the folder MUSIC in the game's.
func (m *Machine) NewAudio(useCD bool) (*Audio, error) {
	disc, err := cdaudio.Open(filepath.Join(m.dir, "MUSIC"), dataSectors)
	if err != nil {
		return nil, fmt.Errorf("CD music: %w", err)
	}
	m.audio = &Audio{Driver: sound.New(), cd: cdaudio.NewPlayer(disc, sound.Rate), useCD: useCD, volume: 255}
	return m.audio, nil
}

// HasCD tells whether there are CD tracks.
func (a *Audio) HasCD() bool { return len(a.cd.Disc().Tracks) > 0 }

// UseCD tells whether CD tracks play where the game has them.
func (a *Audio) UseCD() bool { return a.useCD && a.HasCD() }

// SetCD picks CD tracks or modules; the music starts over.
func (a *Audio) SetCD(on bool) {
	was := a.UseCD()
	a.useCD = on
	a.change = a.UseCD() != was
}

// String is what plays, for logs.
func (a *Audio) String() string {
	slot, order, jingle := a.Driver.Position()
	s := fmt.Sprintf("module %d order %d volume %d", slot, order, a.Driver.Volume())
	if jingle {
		s += " jingle"
	}
	if a.cd.Playing() {
		s += fmt.Sprintf(", CD track %d volume %d", a.cd.Track, a.volume)
	}
	return s
}

// Close closes the track that plays.
func (a *Audio) Close() { a.cd.Stop() }

// Render gives the next n stereo frames, 16-bit little-endian at sound.Rate.
func (a *Audio) Render(n int) []byte {
	out := a.Driver.Render(n)
	if !a.cd.Playing() {
		return out
	}
	cd := a.cd.Render(n)
	for i := 0; i < len(out); i += 2 {
		s := int(int16(binary.LittleEndian.Uint16(out[i:]))) + int(int16(binary.LittleEndian.Uint16(cd[i:])))*a.volume/255
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(max(-32768, min(s, 32767)))))
	}
	return out
}

// tracks fills in the table of CD tracks, which the game reads from the disc
// before the intro.
func (a *Audio) tracks(m *Machine) {
	d := a.cd.Disc()
	for _, t := range d.Tracks {
		m.put32(cdTracks+4*uint32(t.Number), cdaudio.RedBook(t.Start))
		m.put32(cdTracks+4*uint32(t.Number+1), cdaudio.RedBook(t.Start+t.Sectors))
	}
}

func (a *Audio) has(track uint16) bool {
	_, ok := a.cd.Disc().Start(int(track))
	return track > 1 && ok
}

// first starts the table's first music from its module when its CD track is
// not to play, and tells whether it did.
func (a *Audio) first(m *Machine) bool {
	r := m.get32(firstMusic)
	a.music.order, a.music.slot, a.music.track = m.get16(r+4), m.get16(r+6), m.get16(r+8)
	a.music.options, a.music.repeat = m.C.Mem[Base+r+10], true
	if a.UseCD() && a.has(a.music.track) {
		return false
	}
	m.put16(musicTrack, 0)
	m.put16(musicKind, 0xFFFE)
	m.put16(musicOrder, a.music.order)
	m.put16(musicSlot, a.music.slot)
	return true
}

// frame runs before the game looks at the music it was asked for.
func (a *Audio) frame(m *Machine) {
	kind, track := int16(m.get16(musicKind)), m.get16(musicTrack)
	options := &m.C.Mem[Base+musicOptions]
	if a.again {
		m.put16(afterTrack, 0)
		a.again = false
	}
	switch {
	case kind < 0 || kind == 0 && track != 0:
		a.music.order, a.music.slot, a.music.track = m.get16(musicOrder), m.get16(musicSlot), track
		a.music.options, a.music.repeat = *options, false
		a.change = false
	case kind == 0 && a.change && !a.Driver.InJingle():
		kind, track = -2, a.music.track
		m.put16(musicKind, 0xFFFE)
		m.put16(musicOrder, a.music.order)
		m.put16(musicSlot, a.music.slot)
		m.put16(musicTrack, track)
		*options = a.music.options
		a.change, a.again = false, a.music.repeat
	}
	if track != 0 && !(a.UseCD() && a.has(track)) {
		m.put16(musicTrack, 0)
	}
	// The game times a track by its frames, but counts at most 61 of them
	// a second, so in the 70 Hz modes it would cut the track short. Go by
	// the track instead.
	if n := int32(m.get32(trackFrames)); a.UseCD() && *options&1 != 0 && n > 0 {
		if !a.cd.Playing() {
			m.put32(trackFrames, 1)
		} else if n == 1 {
			m.put32(trackFrames, 2)
		}
	}
}

// call is the sound driver's one entry, function number in EAX.
func (a *Audio) call(m *Machine) {
	c, d := m.C, a.Driver
	switch c.EAX {
	case 0x01:
		d.Start()
	case 0x02:
		d.Pause()
	case 0x03, 0x0B:
		d.Stop()
	case 0x04:
		name := m.text(c.ESB + c.EDX)
		b, err := m.open(name)
		if err == nil {
			err = d.Load(int(c.BL()), b)
		}
		if err != nil && !os.IsNotExist(err) { // table 4 has one module
			m.stop("%s: %v", name, err)
		}
	case 0x05:
		d.Unload(int(c.BL()))
	case 0x06:
		if f, ok := m.callbacks[0x11]; ok && d.Ended() {
			m.callback(f)
		}
	case 0x07:
		d.Sample(int(c.DL()), int(c.CH()), int(c.CL()), int(c.BL()), int(c.BH()))
	case 0x08:
		d.Play(int(c.CL()), int(c.BL()))
	case 0x09:
		at := c.FSB + c.ESI
		d.Raw(int(c.DL()), c.Mem[at:at+c.ECX], int(c.BL()), int(c.BH()))
	case 0x0A:
		d.Jingle(int(c.CL()), int(c.BL()))
	case 0x0C:
		d.SetVolume(int(c.BX()))
	case 0x12:
		c.EAX = 0
		if d.Busy(int(c.DL())) {
			c.EAX = 1
		}
	}
}

// mscdex answers a request to the CD's driver, int 2Fh AX=1510h. The game
// has put it, with its data, at the start of the real-mode buffer.
func (a *Audio) mscdex(m *Machine) {
	r := m.C.Mem[lowMem:]
	status := uint16(0x100) // done
	switch r[2] {
	case 0x0C: // control
		at := binary.LittleEndian.Uint16(r[0x0E:])
		if r[at] == 3 { // the volume by channel
			a.volume = int(r[at+2])
		}
	case 0x84: // play
		start, count := binary.LittleEndian.Uint32(r[0x0E:]), int32(binary.LittleEndian.Uint32(r[0x12:]))
		if err := a.cd.Play(cdaudio.HSG(start), int(count)); err != nil {
			fmt.Fprintln(os.Stderr, "CD music:", err)
		}
	case 0x85:
		a.cd.Stop()
	}
	if a.cd.Playing() {
		status |= 0x200
	}
	binary.LittleEndian.PutUint16(r[3:], status)
}

// Track is the CD track that is heard, 0 for none.
func (a *Audio) Track() int {
	if a.volume == 0 {
		return 0
	}
	return a.cd.Track
}
