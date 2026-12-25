package dos

import (
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"

	"pinballillusions/internal/archive"
	"pinballillusions/internal/sound"
)

// frames of sound in a sector of the CD
const sectorFrames = sound.Rate / cdaudio.SectorsPerSecond

// cdPlayer is the CD drive. It counts what it plays, so that it can go on at
// the same place in another run, and while it is muted it only counts.
type cdPlayer struct {
	player        *cdaudio.Player
	track         int // 0 when it is stopped
	start         int // a sector
	total, played int // frames of sound
	muted         bool
}

func (p *cdPlayer) Disc() *cdaudio.Disc { return p.player.Disc() }

// Playing tells whether audio plays.
func (p *cdPlayer) Playing() bool { return p.played < p.total }

// Stop ends the audio.
func (p *cdPlayer) Stop() {
	p.player.Stop()
	p.track, p.start, p.total, p.played = 0, 0, 0, 0
}

// Play plays count sectors from sector start, within a track.
func (p *cdPlayer) Play(start, count int) error {
	p.Stop()
	t, ok := p.Disc().Find(start)
	if !ok {
		return nil
	}
	if start = max(start, t.Start); min(count, t.Start+t.Sectors-start) <= 0 {
		return nil
	}
	p.track, p.start, p.total = t.Number, start, min(count, t.Start+t.Sectors-start)*sectorFrames
	return p.open()
}

// open has the player go on from where the count is.
func (p *cdPlayer) open() error {
	if p.muted || !p.Playing() {
		return nil
	}
	sector := p.played / sectorFrames
	if err := p.player.Play(p.start+sector, p.total/sectorFrames-sector); err != nil {
		p.Stop()
		return err
	}
	p.player.Render(p.played % sectorFrames)
	return nil
}

// mute stops the sound but not the count, or goes on with both.
func (p *cdPlayer) mute(on bool) error {
	p.muted = on
	p.player.Stop()
	return p.open()
}

// Render gives n stereo frames.
func (p *cdPlayer) Render(n int) []byte {
	p.played = min(p.played+n, p.total)
	ended := !p.Playing()
	if p.muted {
		if ended {
			p.Stop()
		}
		return make([]byte, 4*n)
	}
	out := p.player.Render(n)
	if ended || !p.player.Playing() {
		p.Stop()
	}
	return out
}

func (p *cdPlayer) archive(a *archive.Archive) {
	if a.Reading() {
		p.Stop()
	}
	archive.Number(a, &p.track, &p.start, &p.total, &p.played)
}
