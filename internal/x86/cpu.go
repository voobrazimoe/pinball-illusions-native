// Package x86 is the 32-bit protected-mode machine that code translated by
// tools/x86go.py runs on: registers, flags, selectors, memory and the
// arithmetic helpers that set flags the way the 386 does. Translated code is
// built from the player's own copy of the game and never committed; this
// package holds no game code.
package x86

import (
	"encoding/binary"
	"fmt"
)

type CPU struct {
	EAX, EBX, ECX, EDX, ESI, EDI, EBP, ESP uint32

	// selectors, and the bases of the segments they stand for
	CS, DS, ES, FS, GS, SS       uint16
	CSB, DSB, ESB, FSB, GSB, SSB uint32

	CF, ZF, SF, OF, AF, PF, DF, IF bool

	Mem   []byte
	Bases []uint32 // segment base by selector / 8
	Code  uint32   // linear address of the program

	// Ret is the address the last ret popped. A caller compares it with
	// its own return site; anything else is a ret used as a jump.
	Ret uint32

	// Funcs holds the routines by their address from Code.
	Funcs map[uint32]func()
	// Ports holds what replaces a routine, by address. It does not see the
	// return address.
	Ports map[uint32]func()
	Int   func(n byte)
	In    func(port uint16) uint8
	Out   func(port uint16, v uint8)
	// Hook is called at the addresses the generator was asked to mark. For
	// a mark with a target, true means go there.
	Hook  func(addr uint32) bool
	Trace func(addr uint32) // before every instruction in a --trace build
	Video Video
}

// Video is the card behind linear A0000-AFFFF.
type Video interface {
	Read(off uint16) uint8
	Write(off uint16, v uint8)
}

func New(size int) *CPU { return &CPU{Mem: make([]byte, size), Bases: make([]uint32, 0x800)} }

// registers by part
func (c *CPU) AX() uint16 { return uint16(c.EAX) }
func (c *CPU) BX() uint16 { return uint16(c.EBX) }
func (c *CPU) CX() uint16 { return uint16(c.ECX) }
func (c *CPU) DX() uint16 { return uint16(c.EDX) }
func (c *CPU) SI() uint16 { return uint16(c.ESI) }
func (c *CPU) DI() uint16 { return uint16(c.EDI) }
func (c *CPU) BP() uint16 { return uint16(c.EBP) }
func (c *CPU) SP() uint16 { return uint16(c.ESP) }
func (c *CPU) AL() uint8  { return uint8(c.EAX) }
func (c *CPU) BL() uint8  { return uint8(c.EBX) }
func (c *CPU) CL() uint8  { return uint8(c.ECX) }
func (c *CPU) DL() uint8  { return uint8(c.EDX) }
func (c *CPU) AH() uint8  { return uint8(c.EAX >> 8) }
func (c *CPU) BH() uint8  { return uint8(c.EBX >> 8) }
func (c *CPU) CH() uint8  { return uint8(c.ECX >> 8) }
func (c *CPU) DH() uint8  { return uint8(c.EDX >> 8) }

func word(r *uint32, v uint16) { *r = *r&0xFFFF0000 | uint32(v) }
func low(r *uint32, v uint8)   { *r = *r&0xFFFFFF00 | uint32(v) }
func high(r *uint32, v uint8)  { *r = *r&0xFFFF00FF | uint32(v)<<8 }

func (c *CPU) SetAX(v uint16) { word(&c.EAX, v) }
func (c *CPU) SetBX(v uint16) { word(&c.EBX, v) }
func (c *CPU) SetCX(v uint16) { word(&c.ECX, v) }
func (c *CPU) SetDX(v uint16) { word(&c.EDX, v) }
func (c *CPU) SetSI(v uint16) { word(&c.ESI, v) }
func (c *CPU) SetDI(v uint16) { word(&c.EDI, v) }
func (c *CPU) SetBP(v uint16) { word(&c.EBP, v) }
func (c *CPU) SetSP(v uint16) { word(&c.ESP, v) }
func (c *CPU) SetAL(v uint8)  { low(&c.EAX, v) }
func (c *CPU) SetBL(v uint8)  { low(&c.EBX, v) }
func (c *CPU) SetCL(v uint8)  { low(&c.ECX, v) }
func (c *CPU) SetDL(v uint8)  { low(&c.EDX, v) }
func (c *CPU) SetAH(v uint8)  { high(&c.EAX, v) }
func (c *CPU) SetBH(v uint8)  { high(&c.EBX, v) }
func (c *CPU) SetCH(v uint8)  { high(&c.ECX, v) }
func (c *CPU) SetDH(v uint8)  { high(&c.EDX, v) }

// segments
func (c *CPU) Base(sel uint16) uint32 { return c.Bases[sel>>3] }
func (c *CPU) SetCS(s uint16)         { c.CS, c.CSB = s, c.Base(s) }
func (c *CPU) SetDS(s uint16)         { c.DS, c.DSB = s, c.Base(s) }
func (c *CPU) SetES(s uint16)         { c.ES, c.ESB = s, c.Base(s) }
func (c *CPU) SetFS(s uint16)         { c.FS, c.FSB = s, c.Base(s) }
func (c *CPU) SetGS(s uint16)         { c.GS, c.GSB = s, c.Base(s) }
func (c *CPU) SetSS(s uint16)         { c.SS, c.SSB = s, c.Base(s) }

// memory, by linear address
const videoBase, videoSize = 0xA0000, 0x10000

func (c *CPU) R8(a uint32) uint8 {
	if a-videoBase < videoSize {
		return c.Video.Read(uint16(a))
	}
	return c.Mem[a]
}
func (c *CPU) R16(a uint32) uint16 {
	if a-videoBase < videoSize {
		return uint16(c.R8(a)) | uint16(c.R8(a+1))<<8
	}
	return binary.LittleEndian.Uint16(c.Mem[a:])
}
func (c *CPU) R32(a uint32) uint32 {
	if a-videoBase < videoSize {
		return uint32(c.R16(a)) | uint32(c.R16(a+2))<<16
	}
	return binary.LittleEndian.Uint32(c.Mem[a:])
}
func (c *CPU) W8(a uint32, v uint8) {
	if a-videoBase < videoSize {
		c.Video.Write(uint16(a), v)
		return
	}
	c.Mem[a] = v
}
func (c *CPU) W16(a uint32, v uint16) {
	if a-videoBase < videoSize {
		c.W8(a, uint8(v))
		c.W8(a+1, uint8(v>>8))
		return
	}
	binary.LittleEndian.PutUint16(c.Mem[a:], v)
}
func (c *CPU) W32(a uint32, v uint32) {
	if a-videoBase < videoSize {
		c.W16(a, uint16(v))
		c.W16(a+2, uint16(v>>16))
		return
	}
	binary.LittleEndian.PutUint32(c.Mem[a:], v)
}

// stack
func (c *CPU) Push(v uint32)   { c.ESP -= 4; c.W32(c.SSB+c.ESP, v) }
func (c *CPU) Pop() uint32     { v := c.R32(c.SSB + c.ESP); c.ESP += 4; return v }
func (c *CPU) Push16(v uint16) { c.ESP -= 2; c.W16(c.SSB+c.ESP, v) }
func (c *CPU) Pop16() uint16   { v := c.R16(c.SSB + c.ESP); c.ESP += 2; return v }

func (c *CPU) Pushad() {
	sp := c.ESP
	for _, v := range [...]uint32{c.EAX, c.ECX, c.EDX, c.EBX, sp, c.EBP, c.ESI, c.EDI} {
		c.Push(v)
	}
}
func (c *CPU) Popad() {
	c.EDI, c.ESI, c.EBP = c.Pop(), c.Pop(), c.Pop()
	c.Pop()
	c.EBX, c.EDX, c.ECX, c.EAX = c.Pop(), c.Pop(), c.Pop(), c.Pop()
}

// Flags returns the low word of EFLAGS.
func (c *CPU) Flags() uint32 {
	f := uint32(2)
	for i, b := range [...]bool{0: c.CF, 2: c.PF, 4: c.AF, 6: c.ZF, 7: c.SF, 9: c.IF, 10: c.DF, 11: c.OF} {
		if b {
			f |= 1 << i
		}
	}
	return f
}
func (c *CPU) SetFlags(f uint32) {
	c.CF, c.PF, c.AF = f&1 != 0, f&4 != 0, f&0x10 != 0
	c.ZF, c.SF, c.IF = f&0x40 != 0, f&0x80 != 0, f&0x200 != 0
	c.DF, c.OF = f&0x400 != 0, f&0x800 != 0
}

// Resume settles a call whose ret did not come back to its return site
// next. A ret to a known routine is a jump through the stack ("push ebx;
// ret"): run that routine, whose own ret pops the real return address.
// Anything else returns from an outer routine: report true so the caller
// returns as well.
func (c *CPU) Resume(next uint32) bool {
	for c.Ret != next {
		f := c.Funcs[c.Ret]
		if f == nil {
			return true
		}
		f()
	}
	return false
}

// Ported runs what replaces the routine at addr, if there is something, and
// returns from the routine.
func (c *CPU) Ported(addr uint32) bool {
	f := c.Ports[addr]
	if f == nil {
		return false
	}
	ret := c.Pop()
	f()
	c.Ret = ret
	return true
}

// Call runs the routine at addr (a call or jump through a register or memory).
func (c *CPU) Call(addr uint32) {
	f := c.Funcs[addr]
	if f == nil {
		panic(fmt.Sprintf("x86: no routine at %X", addr))
	}
	f()
}

// CallFar runs the routine a far pointer in memory names. The caller has
// pushed CS and the return address.
func (c *CPU) CallFar(ptr uint32) { c.Far(c.R16(ptr+4), c.R32(ptr)) }

// Far enters the routine at sel:off. The program runs under more than one
// selector for the same code, so routines are looked up by where they lie
// from Code, the linear address the program is loaded at.
func (c *CPU) Far(sel uint16, off uint32) {
	c.SetCS(sel)
	c.Call(c.CSB + off - c.Code)
}

// RetFar leaves a routine entered by a far call.
func (c *CPU) RetFar() { c.Ret = c.Pop(); c.SetCS(uint16(c.Pop())) }
