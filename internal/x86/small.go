package x86

import "fmt"

// Small runs 16-bit code at the linear address code until it returns with a
// 32-bit far return. The menu's animation writes such code for itself:
// straight lines of moves by DS:SI and DS:DI, and of additions to them.
// Those few instructions are all it knows.
func (c *CPU) Small(code uint32) {
	next := func() uint8 { v := c.Mem[code]; code++; return v }
	next16 := func() uint16 { v := uint16(next()); return v | uint16(next())<<8 }
	// address is a memory operand with register r in its middle bits
	address := func(r uint8) uint32 {
		m := next()
		at := c.SI()
		switch {
		case m>>3&7 != r || m&7 != 4 && m&7 != 5:
			panic(fmt.Sprintf("x86: 16-bit operand %02X", m))
		case m&7 == 5:
			at = c.DI()
		}
		switch m >> 6 {
		case 0:
		case 1:
			at += uint16(int8(next()))
		case 2:
			at += next16()
		default:
			panic(fmt.Sprintf("x86: 16-bit operand %02X", m))
		}
		return c.DSB + uint32(at)
	}
	for {
		switch op := next(); op {
		case 0x8A: // mov al, [si+n]
			c.SetAL(c.R8(address(0)))
		case 0x88: // mov [di+n], bh
			c.W8(address(7), c.BH())
		case 0xC6: // mov byte [di+n], n
			at := address(0)
			c.W8(at, next())
		case 0x26: // with si, es:[n]
			op, m := next(), next()
			v := c.R16(c.ESB + uint32(next16()))
			switch {
			case op == 0x8B && m == 0x36: // mov
				c.SetSI(v)
			case op == 0x03 && m == 0x36: // add
				c.SetSI(Add(c, c.SI(), v, false))
			default:
				panic(fmt.Sprintf("x86: 16-bit opcode 26 %02X %02X", op, m))
			}
		case 0x81: // add di, n
			if m := next(); m != 0xC7 {
				panic(fmt.Sprintf("x86: 16-bit opcode 81 %02X", m))
			}
			c.SetDI(Add(c, c.DI(), next16(), false))
		case 0x66: // retfd
			if op = next(); op != 0xCB {
				panic(fmt.Sprintf("x86: 16-bit opcode 66 %02X", op))
			}
			c.RetFar()
			return
		default:
			panic(fmt.Sprintf("x86: 16-bit opcode %02X", op))
		}
	}
}
