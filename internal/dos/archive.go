package dos

import (
	"maps"
	"slices"

	"pinballillusions/internal/archive"
)

// AtRest has f run whenever a table is about to run the routine of its state.
// Only then is the whole game in what Archive has, and nothing in the calls
// that are under way. The machine must run internal/port.
func (m *Machine) AtRest(f func()) {
	if m.game != nil {
		m.game.AtRest = f
	}
}

// Archive is the state of the game. It is complete at rest; it can be read
// then too, by a machine that runs a table of the same game. At other times it
// is good for comparing two machines.
func (m *Machine) Archive(a *archive.Archive) {
	c := m.C
	archive.Number(a, &m.heap)
	if a.Reading() && (m.heap < heap || m.heap > memSize) {
		m.stop("%v", archive.ErrDamaged)
	}
	a.Fixed(c.Mem[Base:m.heap])
	for _, r := range []*uint32{&c.EAX, &c.EBX, &c.ECX, &c.EDX, &c.ESI, &c.EDI, &c.EBP,
		&c.CSB, &c.DSB, &c.ESB, &c.FSB, &c.GSB, &c.SSB} { // the stack is each machine's own
		archive.Number(a, r)
	}
	archive.Number(a, &c.CS, &c.DS, &c.ES, &c.FS, &c.GS, &c.SS)
	a.Flag(&c.CF, &c.ZF, &c.SF, &c.OF, &c.AF, &c.PF, &c.DF, &c.IF)
	for i := range c.Bases {
		archive.Number(a, &c.Bases[i])
	}

	m.VGA.Archive(a)
	archive.Slice(a, &m.free, func(b *block) { archive.Number(a, &b.at, &b.size) })
	pairs(a, &m.sizes, func(n *uint32) { archive.Number(a, n) })
	vector := func(f *far) { archive.Number(a, &f.sel); archive.Number(a, &f.off) }
	pairs(a, &m.vectors, vector)
	pairs(a, &m.callbacks, vector)
	a.Flag(m.flags()...)
	archive.Number(a, &m.Frame, &m.time, &m.started)
	archive.Number(a, &m.scancode)
	a.Flag(&m.undrawn, &m.timer)
	archive.Slice(a, &m.code16, func(at *uint32) { archive.Number(a, at) })
	archive.Number(a, &m.driver)
	if a.Reading() {
		for _, at := range m.code16 {
			c.Funcs[at] = func() { c.Small(Base + at) }
		}
		c.Funcs[m.driver] = m.sound
	}

	m.game.Archive(a)
	has := m.audio != nil
	if a.Flag(&has); has && m.audio != nil {
		m.audio.archive(a, m)
	}
}

func (m *Machine) flags() (parts []*bool) {
	for i := range m.selectors {
		parts = append(parts, &m.selectors[i])
	}
	return parts
}

// pairs is a map, in the order of its keys.
func pairs[K archive.Integer, V any](a *archive.Archive, p *map[K]V, value func(*V)) {
	keys := slices.Sorted(maps.Keys(*p))
	archive.Slice(a, &keys, func(k *K) { archive.Number(a, k) })
	if a.Reading() {
		*p = map[K]V{}
	}
	for _, k := range keys {
		v := (*p)[k]
		value(&v)
		(*p)[k] = v
	}
}

func (a *Audio) archive(s *archive.Archive, m *Machine) {
	for slot := range a.modules {
		name := []byte(a.modules[slot])
		archive.Slice(s, &name, func(b *byte) { archive.Number(s, b) })
		if !s.Reading() {
			continue
		}
		a.unload(slot)
		if len(name) != 0 {
			if err := a.load(m, slot, string(name)); err != nil {
				m.stop("%s: %v", name, err)
			}
		}
	}
	a.Driver.Archive(s)
	a.cd.archive(s)
	s.Flag(&a.useCD, &a.event, &a.music.repeat, &a.change, &a.inMenu, &a.again)
	archive.Number(s, &a.volume, &a.rest)
	archive.Number(s, &a.music.order, &a.music.slot, &a.music.track)
	archive.Number(s, &a.music.options)
}

// Mute has the CD tracks go on without being read, which takes time, or goes
// on with them.
func (a *Audio) Mute(on bool) error { return a.cd.mute(on) }
