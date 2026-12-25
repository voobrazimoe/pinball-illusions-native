package sound

import "pinballillusions/internal/archive"

// Archive is what the driver plays and where it is, but not the modules, which
// are loaded before.
func (d *Driver) Archive(a *archive.Archive) {
	for i := range d.voices {
		d.voices[i].archive(a)
	}
	d.saved.archive(a)
	d.at.archive(a)
	d.back.archive(a)
	a.Flag(&d.started, &d.paused, &d.halted, &d.jingle, &d.ending, &d.ended)
	archive.Number(a, &d.volume, &d.left, &d.brk, &d.jumpRow)
	archive.Number(a, &d.tick, &d.delayRows)
}

// archive has the samples themselves: they can be of a module that is gone.
func (s *source) archive(a *archive.Archive) {
	archive.Slice(a, &s.pcm, func(p *int8) {
		b := [1]byte{byte(*p)}
		a.Fixed(b[:])
		*p = int8(b[0])
	})
	archive.Number(a, &s.start, &s.end)
	archive.Number(a, &s.pos, &s.step)
}

func (v *voice) archive(a *archive.Archive) {
	v.source.archive(a)
	a.Flag(&v.effect, &v.vibrato.on)
	archive.Number(a, &v.do)
	archive.Number(a, &v.volume, &v.fine, &v.note, &v.period, &v.offset, &v.speed, &v.target, &v.change,
		&v.vibrato.speed, &v.vibrato.depth, &v.loop, &v.loops)
	archive.Number(a, &v.arp[0], &v.arp[1])
	archive.Number(a, &v.vibrato.phase, &v.every, &v.count)
}

func (p *position) archive(a *archive.Archive) {
	archive.Number(a, &p.slot, &p.order, &p.row)
	archive.Number(a, &p.speed)
}
