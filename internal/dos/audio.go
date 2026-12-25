package dos

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"

	"pinballillusions/internal/sound"
)

const (
	// the music that the game asks for, a word each
	musicTrack = 0xF5BE // CD track, 0 for none
	musicKind  = 0xF5C2 // below 0 music, above 0 a jingle, 0 nothing
	musicOrder = 0xF5C6
	musicSlot  = 0xF5C8

	musicOptions = 0xCB97 // bit 0: the CD track repeats
	trackFrames  = 0x9DBD // game frames until the CD track repeats or ends
	afterTrack   = 0x9CE6 // order to play after the CD track, 0 to repeat it
	firstMusic   = 0xF470 // the table's record: ?, kind, order, slot, track, options

	menuCD    = 0x1534 // 1 while the menu's CD track plays; its module waits
	menuTrack = 51

	startTrack = 0x9BE5 // the call that plays the table's first CD track
	musicFrame = 0x9DC7 // the music's part of a frame

	attractState = 1
	attractRest  = 60 // frames for the last notes before attractAgain
)

// Audio is the sound card and the CD of a Machine. The CD version of the
// game plays CD tracks for the longer pieces and modules for the rest, but
// each of those pieces is in the modules too, so it can do without the CD.
type Audio struct {
	Driver *sound.Driver
	cd     *cdPlayer
	useCD  bool
	volume int  // of the CD, 0 to 255
	event  bool // the CD track is for an event, like a jingle

	// Mode is what of the music is heard.
	Mode music.Mode

	// the last music that was not a jingle
	music struct {
		order, slot, track uint16
		options            uint8
		repeat             bool // the track plays over and over, not once
	}
	change bool // ask for it again
	inMenu bool // with music of its own, not the end of the intro's
	again  bool // it was, for a track that repeats
	rest   int  // frames of the attract mode since the music has stopped

	modules [2]string // the files in the driver's slots
}

// NewAudio gives m sound; without it, the game runs as in tools/oracle.py.
// CD tracks come from the folder MUSIC in the game's.
func (m *Machine) NewAudio(useCD bool) (*Audio, error) {
	disc, err := cdaudio.Open(filepath.Join(m.dir, "MUSIC"), dataSectors)
	if err != nil {
		return nil, fmt.Errorf("CD music: %w", err)
	}
	a := &Audio{Driver: sound.New(), cd: &cdPlayer{player: cdaudio.NewPlayer(disc, sound.Rate)}, useCD: useCD, volume: 255}
	a.Driver.Silent = a.silent
	m.audio = a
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
		s += fmt.Sprintf(", CD track %d volume %d", a.cd.track, a.volume)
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
	if a.silent(a.event) {
		return out
	}
	for i := 0; i < len(out); i += 2 {
		s := int(int16(binary.LittleEndian.Uint16(out[i:]))) + int(int16(binary.LittleEndian.Uint16(cd[i:])))*a.volume/255
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(max(-32768, min(s, 32767)))))
	}
	return out
}

// silent tells whether Mode leaves out the background music, or the jingles.
func (a *Audio) silent(jingle bool) bool {
	if jingle {
		return !a.Mode.JinglesOn()
	}
	return !a.Mode.Background()
}

func (a *Audio) has(track uint16) bool {
	_, ok := a.cd.Disc().Start(int(track))
	return track > 1 && ok
}

func (a *Audio) firstMusic(m *Machine) {
	r := m.get32(firstMusic)
	a.music.order, a.music.slot, a.music.track = m.get16(r+4), m.get16(r+6), m.get16(r+8)
	a.music.options, a.music.repeat = m.C.Mem[Base+r+10], true
}

// first starts the table's first music from its module when its CD track is
// not to play, and tells whether it did.
func (a *Audio) first(m *Machine) bool {
	a.firstMusic(m)
	a.event = false
	if a.UseCD() && a.has(a.music.track) {
		return false
	}
	m.put16(musicTrack, 0)
	m.put16(musicKind, 0xFFFE)
	m.put16(musicOrder, a.music.order)
	m.put16(musicSlot, a.music.slot)
	return true
}

// attractAgain asks for the table's first music when that of a game's end has
// stopped. The tunes of tables 1 and 3 go on with it by themselves; those of
// 2 and 4 stop, and the original stays silent then.
func (a *Audio) attractAgain(m *Machine) {
	if m.State() != attractState || !a.Driver.Halted() || a.cd.Playing() && a.volume != 0 {
		a.rest = 0
		return
	}
	if a.rest++; a.rest < attractRest {
		return
	}
	a.rest = 0
	a.firstMusic(m)
	a.change = true
}

// menuFrame runs in every frame of the menu. When a table was left, its music
// is a CD track, and its module only when that has ended.
func (a *Audio) menuFrame(m *Machine) {
	on := &m.C.Mem[Base+menuCD]
	a.inMenu = a.inMenu || *on == 1
	a.event = false
	switch {
	case !a.inMenu:
	case *on == 1 && !(a.UseCD() && a.cd.Playing()):
		*on = 0
		a.Driver.SetVolume(256)
	case a.change && a.UseCD() && a.has(menuTrack):
		start, _ := a.cd.Disc().Start(menuTrack)
		if t, ok := a.cd.Disc().Find(start); ok && a.cd.Play(t.Start, t.Sectors) == nil {
			*on = 1
			a.Driver.SetVolume(0)
		}
	}
	a.change = false
}

// frame runs before the game looks at the music it was asked for.
func (a *Audio) frame(m *Machine) {
	kind, track := int16(m.get16(musicKind)), m.get16(musicTrack)
	options := &m.C.Mem[Base+musicOptions]
	a.inMenu = false
	if a.again {
		m.put16(afterTrack, 0)
		a.again = false
	}
	if kind == 0 && track == 0 {
		a.attractAgain(m)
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
	if track != 0 {
		a.event = kind > 0
		if !a.UseCD() || !a.has(track) {
			m.put16(musicTrack, 0)
		}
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

func (a *Audio) load(m *Machine, slot int, name string) error {
	b, err := m.open(name)
	if err != nil {
		return err
	}
	if err := a.Driver.Load(slot, b); err != nil {
		return err
	}
	a.modules[slot] = name
	return nil
}

func (a *Audio) unload(slot int) {
	a.Driver.Unload(slot)
	if slot < len(a.modules) {
		a.modules[slot] = ""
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
		err := a.load(m, int(c.BL()), name)
		if err != nil && !os.IsNotExist(err) { // table 4 has one module
			m.stop("%s: %v", name, err)
		}
	case 0x05:
		a.unload(int(c.BL()))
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

// request does what the program asks of the CD, with the request at the start
// of r, and tells whether a track plays.
func (a *Audio) request(r []byte) bool {
	switch r[2] {
	case 0x0C: // control
		at := binary.LittleEndian.Uint16(r[0x0E:])
		if r[at] == 3 { // the volume by channel
			a.volume = int(r[at+2])
		}
	case 0x84: // play
		start, count := binary.LittleEndian.Uint32(r[0x0E:]), int32(binary.LittleEndian.Uint32(r[0x12:]))
		if !a.UseCD() {
			break
		}
		if err := a.cd.Play(cdaudio.HSG(start), int(count)); err != nil {
			fmt.Fprintln(os.Stderr, "CD music:", err)
		}
	case 0x85:
		a.cd.Stop()
	}
	return a.cd.Playing()
}

// Track is the CD track that is heard, 0 for none.
func (a *Audio) Track() int {
	if a.volume == 0 {
		return 0
	}
	return a.cd.track
}
