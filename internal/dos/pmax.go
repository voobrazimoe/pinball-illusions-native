package dos

import (
	"bytes"
	"strings"
)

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
	case n == 0x21 && c.AH() == 9:
		m.stop("the program says: %s", strings.SplitN(m.text(c.DSB+c.EDX), "$", 2)[0])
	case n == 0x21 && c.AH() == 0x4C:
		m.stop("the program ended, code %d", c.AL())
	case n == 0x10:
		m.VGA.BIOSMode(c.AX())
	case n == 0x2F && c.AX() == 0x1510 && m.audio != nil:
		m.audio.mscdex(m)
	case n == 0x2F:
		c.SetBX(0) // no MSCDEX: no CD music
	default:
		m.stop("int %02Xh AX=%04Xh is not known", n, c.AX())
	}
}

func (m *Machine) service(f uint16) bool {
	c := m.C
	switch f {
	case 0x9202, 0x9205, 0x9208, 0x9309, 0x930D, 0x9314, 0x9406, 0x9408:
		// freeing, attributes, saving the options, start of the archive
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
		copy(c.Mem[lowMem+at:], "\r\x00")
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
	case 0x9407: // the options record: none saved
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
	case strings.HasSuffix(base, ".BPC"):
		m.prog.Modules[m.table-1](c, a-Base)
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
		if m.audio != nil {
			m.audio.call(m)
		}
	}
	c.CF = false
	c.RetFar()
}

func (m *Machine) alloc(n uint32) uint32 {
	a := m.heap
	if n > memSize-a {
		m.stop("out of memory")
	}
	m.heap = (a + n + 0xFFF) &^ 0xFFF
	return a
}

func (m *Machine) selector(base uint32) uint16 {
	s := m.nextSelector
	if int(s>>3) >= len(m.C.Bases) {
		m.stop("out of selectors")
	}
	m.nextSelector += 8
	m.C.Bases[s>>3] = base
	return s
}

func (m *Machine) text(a uint32) string {
	s, _, _ := bytes.Cut(m.C.Mem[a:a+128], []byte{0})
	return string(s)
}
