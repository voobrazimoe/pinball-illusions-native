package dos

import (
	"bytes"
	"slices"
	"strings"
)

// thanks is the text the program ends with when the player quits.
const thanks = 0x7B4

// The services of the pMAX DOS extender, as far as the game uses them: int
// 92h memory, int 93h selectors and vectors, int 94h the archive's files.
func (m *Machine) interrupt(n byte) {
	c := m.C
	if n >= 0x92 && n <= 0x94 {
		c.CF = false
		if !m.service(uint16(n)<<8 | uint16(c.AH())) {
			m.stop("int %02Xh AH=%02Xh is not known", n, c.AH())
		}
		return
	}
	switch {
	case n == 0x21 && c.AH() == 9 && c.EDX == thanks:
		panic(exit{ErrQuit})
	case n == 0x21 && c.AH() == 9:
		m.stop("the program says: %s", strings.SplitN(m.text(c.DSB+c.EDX), "$", 2)[0])
	case n == 0x21 && c.AH() == 0x4C:
		m.stop("the program ended, code %d", c.AL())
	case n == 0x10 && c.AH() == 0x0F:
		c.SetAL(m.VGA.Mode())
	case n == 0x10 && c.AH() == 0x1B: // the mode's colors and lines
		if h := m.VGA.Height(); h != 0 {
			at := c.ESB + uint32(c.DI())
			c.W16(at+0x27, 256)
			c.W8(at+0x2A, h)
		}
	case n == 0x10:
		m.VGA.BIOSMode(c.AX())
	case n == 0x16 && c.AH() == 0: // wait for a key
		for len(m.typed) == 0 {
			m.endFrame()
		}
		c.SetAX(m.typed[0])
		m.typed = m.typed[1:]
	case n == 0x2F && c.AX() == 0x1500: // MSCDEX: one drive, D:
		c.SetBX(1)
		c.SetCX(3)
	case n == 0x2F:
		m.mscdex()
	default:
		m.stop("int %02Xh AX=%04Xh is not known", n, c.AX())
	}
}

func (m *Machine) service(f uint16) bool {
	c := m.C
	switch f {
	case 0x9208, 0x9309, 0x9408: // attributes, start of the archive
	case 0x9202: // free a block by its linear address
		m.release(c.EBX)
	case 0x9205: // free a block with its selector
		if s := c.BX() >> 3; s >= firstSelector>>3 && m.selectors[s] {
			m.release(c.Base(c.BX()))
			m.selectors[s] = false
		}
	case 0x930D: // free a selector
		if s := c.BX() >> 3; s >= firstSelector>>3 {
			m.selectors[s] = false
		}
	case 0x9314: // access rights: the game makes a block 16-bit code
		if a := c.Base(c.BX()); c.CX()&0x4008 == 8 {
			c.Funcs[a-Base] = func() { c.Small(a) }
			m.code16 = append(m.code16, a-Base)
		}
	case 0x9204, 0x9207, 0x920A: // block with a selector
		c.SetAX(m.selector(m.alloc(c.EBX)))
	case 0x9201, 0x9206, 0x9209: // block, linear address
		c.EAX = m.alloc(c.EBX)
	case 0x920B: // free memory
		c.EAX, c.EBX, c.ECX, c.EDX = memSize-m.heap, 0, 0, 0
	case 0x9300:
		m.stop("the program ended, code %d", c.AL())
	case 0x9303: // get an interrupt vector
		v, ok := m.vectors[c.BL()]
		if !ok {
			v.sel = selCode
		}
		c.SetES(v.sel)
		c.EDX = v.off
	case 0x9304:
		m.vectors[c.BL()] = far{c.ES, c.EDX}
	case 0x9305, 0x9306, 0x9307: // video memory at A0000, B0000, B8000
		c.SetAX(selVideo + 8*(f-0x9305))
	case 0x9308: // another selector on the same memory
		c.SetAX(m.selector(c.Base(c.BX())))
	case 0x930B:
		c.EAX = c.Base(c.BX())
	case 0x930C:
		c.SetAX(selFlat)
	case 0x9311: // command line
		const at = 0x1000
		copy(c.Mem[lowMem+at:], m.Args+"\r\x00")
		c.SetAX(selLow)
		c.EDX = at
	case 0x9313: // real-mode buffer
		c.SetAX(selLow)
		c.SetBX(lowMem >> 4)
	case 0x9315: // country
		c.SetAX(0x5553)
	case 0x9401:
		m.loadFile(m.text(c.DSB + c.EDX))
	case 0x9405: // the sound setup's driver
		copy(c.Mem[c.DSB+c.EDX:], "NOSOUND.SDR\x00")
	case 0x9406: // save the options record
		if m.Save != nil {
			m.Save(bytes.Clone(c.Mem[c.DSB+c.EDX:][:RecordSize]))
		}
	case 0x9407: // read it
		copy(c.Mem[c.DSB+c.EDX:][:RecordSize], m.Record)
	default:
		return false
	}
	return true
}

func (m *Machine) loadFile(name string) {
	c := m.C
	d, err := m.open(name)
	if err != nil {
		c.CF = true
		return
	}
	a := m.alloc(uint32(len(d)))
	copy(c.Mem[a:], d)
	c.SetAX(m.selector(a))
	c.EDX = uint32(len(d))
	base := strings.ToUpper(name[strings.LastIndexByte(name, '\\')+1:])
	switch {
	case strings.HasSuffix(base, ".SDR"):
		c.Mem[a] = 0xCB // retf
		c.Funcs[a-Base] = m.sound
		m.driver = a - Base
	case strings.HasSuffix(base, ".BPC"):
		t := base[len(base)-5] - '1' // T001.BPC and on
		if t >= tableCount {
			m.stop("%s is not a table", name)
		}
		if m.prog.Modules != nil {
			m.prog.Modules[t](c, a-Base)
		}
	}
}

// sound is the sound driver's one entry, function number in EAX.
func (m *Machine) sound() {
	c := m.C
	switch c.EAX {
	case 0x0E, 0x0F, 0x11:
		if delete(m.callbacks, c.EAX); c.EDX != 0xFFFFFFFF {
			m.callbacks[c.EAX] = far{c.ES, c.EDX}
		}
	default:
		switch c.EAX {
		case 0x01:
			m.started = m.time
		case 0x0B:
			clear(m.callbacks)
		}
		if m.audio != nil {
			m.audio.call(m)
		}
		if c.EAX == 0x0D { // ticks of 1/50 s since the start
			c.EAX = uint32((m.time - m.started) / (clock / 50))
		}
	}
	c.CF = false
	c.RetFar()
}

// block is free memory from at on.
type block struct{ at, size uint32 }

// alloc gives cleared memory: the first free block that is large enough, or
// else more of the heap.
func (m *Machine) alloc(n uint32) uint32 {
	if n > memSize-heap {
		m.stop("out of memory")
	}
	n = max((n+0xFFF)&^0xFFF, 0x1000)
	a := m.heap
	if i := slices.IndexFunc(m.free, func(b block) bool { return b.size >= n }); i >= 0 {
		b := &m.free[i]
		a = b.at
		if b.at, b.size = b.at+n, b.size-n; b.size == 0 {
			m.free = slices.Delete(m.free, i, i+1)
		}
	} else {
		if n > memSize-a {
			m.stop("out of memory")
		}
		m.heap += n
	}
	m.sizes[a] = n
	clear(m.C.Mem[a : a+n])
	return a
}

// release frees the block at a, if one starts there.
func (m *Machine) release(a uint32) {
	n, ok := m.sizes[a]
	if !ok {
		return
	}
	delete(m.sizes, a)
	i := slices.IndexFunc(m.free, func(b block) bool { return b.at > a })
	if i < 0 {
		i = len(m.free)
	}
	m.free = slices.Insert(m.free, i, block{a, n})
	for _, k := range []int{i, i - 1} { // join it with its neighbours
		if k >= 0 && k+1 < len(m.free) && m.free[k].at+m.free[k].size == m.free[k+1].at {
			m.free[k].size += m.free[k+1].size
			m.free = slices.Delete(m.free, k+1, k+2)
		}
	}
}

func (m *Machine) selector(base uint32) uint16 {
	for i := firstSelector >> 3; i < len(m.selectors); i++ {
		if !m.selectors[i] {
			m.selectors[i] = true
			m.C.Bases[i] = base
			return uint16(i << 3)
		}
	}
	m.stop("out of selectors")
	return 0
}

func (m *Machine) text(a uint32) string {
	s, _, _ := bytes.Cut(m.C.Mem[a:a+128], []byte{0})
	return string(s)
}
