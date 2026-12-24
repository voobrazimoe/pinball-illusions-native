package dos

import (
	"encoding/binary"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"
)

// The program ends without a CD, so there always is one: the tracks that the
// player has or, for a silent machine and a game without them, a stand-in
// with a data track and 50 audio tracks of 80 seconds.
const (
	dataSectors  = 20000
	lastTrack    = 51
	trackSectors = 6000

	cdTracks = 0x35F1B // Red Book start by track number, 4 bytes each
)

// disc is the first sector of each track from 1 on, then the disc's end.
func (m *Machine) disc() (starts []int) {
	starts = []int{0}
	if m.audio == nil || !m.audio.HasCD() {
		for t := 2; t <= lastTrack+1; t++ {
			starts = append(starts, dataSectors+(t-2)*trackSectors)
		}
		return starts
	}
	end := 0
	for _, t := range m.audio.cd.Disc().Tracks {
		for len(starts) < t.Number { // a missing track has no length
			starts = append(starts, t.Start)
		}
		end = t.Start + t.Sectors
	}
	return append(starts, end)
}

// mscdex answers a request to the CD's driver, int 2Fh AX=1510h. The game
// has put it, with its data, at the start of the real-mode buffer.
func (m *Machine) mscdex() {
	r := m.C.Mem[lowMem:]
	status := uint16(0x100) // done
	if r[2] == 3 {          // ask
		d := r[binary.LittleEndian.Uint16(r[0x0E:]):]
		starts := m.disc()
		switch d[0] {
		case 0x0A: // the first and the last track and the disc's end
			d[1], d[2] = 1, uint8(len(starts)-1)
			binary.LittleEndian.PutUint32(d[3:], cdaudio.RedBook(starts[len(starts)-1]))
		case 0x0B: // where a track starts, and its kind
			t := int(d[1])
			if t < 1 || t > len(starts) {
				break
			}
			binary.LittleEndian.PutUint32(d[2:], cdaudio.RedBook(starts[t-1]))
			if d[6] = 0; t == 1 {
				d[6] = 0x40
			}
		}
	}
	if m.audio != nil && m.audio.request(r) {
		status |= 0x200 // busy
	}
	binary.LittleEndian.PutUint16(r[3:], status)
}
