package x86

import (
	"math/bits"
	"unsafe"
)

// Word is an operand: the size of the instruction is its type.
type Word interface{ uint8 | uint16 | uint32 }

func size[T Word]() uint { var v T; return uint(unsafe.Sizeof(v)) * 8 }

func neg[T Word](v T) bool { return v>>(size[T]()-1) != 0 }

func szp[T Word](c *CPU, r T) {
	c.ZF, c.SF, c.PF = r == 0, neg(r), bits.OnesCount8(uint8(r))&1 == 0
}

func bit(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// Add is add and, with the carry given, adc.
func Add[T Word](c *CPU, a, b T, carry bool) T {
	s := uint64(a) + uint64(b) + bit(carry)
	r := T(s)
	c.CF = s>>size[T]() != 0
	c.OF = neg((a ^ r) & (b ^ r))
	c.AF = (a^b^r)&0x10 != 0
	szp(c, r)
	return r
}

// Sub is sub and cmp and, with the borrow given, sbb.
func Sub[T Word](c *CPU, a, b T, borrow bool) T {
	r := a - b - T(bit(borrow))
	c.CF = uint64(a) < uint64(b)+bit(borrow)
	c.OF = neg((a ^ b) & (a ^ r))
	c.AF = (a^b^r)&0x10 != 0
	szp(c, r)
	return r
}

func Inc[T Word](c *CPU, a T) T { cf := c.CF; r := Add(c, a, 1, false); c.CF = cf; return r }
func Dec[T Word](c *CPU, a T) T { cf := c.CF; r := Sub(c, a, 1, false); c.CF = cf; return r }
func Neg[T Word](c *CPU, a T) T { return Sub(c, 0, a, false) }

// Logic sets the flags of and, or, xor and test for their result.
func Logic[T Word](c *CPU, r T) T {
	c.CF, c.OF, c.AF = false, false, false
	szp(c, r)
	return r
}

// Shifts and rotates; the 386 takes the count modulo 32.
func Shl[T Word](c *CPU, a T, n uint8) T {
	if n &= 31; n == 0 {
		return a
	}
	s := uint64(a) << n
	r := T(s)
	c.CF = s>>size[T]()&1 != 0
	c.OF = neg(r) != c.CF
	szp(c, r)
	return r
}

func Shr[T Word](c *CPU, a T, n uint8) T {
	if n &= 31; n == 0 {
		return a
	}
	r := T(uint64(a) >> n)
	c.CF = uint64(a)>>(n-1)&1 != 0
	c.OF = neg(a)
	szp(c, r)
	return r
}

func signed[T Word](a T) int64 { n := 64 - size[T](); return int64(uint64(a)<<n) >> n }

func Sar[T Word](c *CPU, a T, n uint8) T {
	if n &= 31; n == 0 {
		return a
	}
	r := T(signed(a) >> n)
	c.CF = signed(a)>>(n-1)&1 != 0
	c.OF = false
	szp(c, r)
	return r
}

func Rol[T Word](c *CPU, a T, n uint8) T {
	if n &= 31; n == 0 {
		return a
	}
	k := uint(n) % size[T]()
	r := a<<k | a>>(size[T]()-k)
	c.CF = r&1 != 0
	c.OF = neg(r) != c.CF
	return r
}

func Ror[T Word](c *CPU, a T, n uint8) T {
	if n &= 31; n == 0 {
		return a
	}
	k := uint(n) % size[T]()
	r := a>>k | a<<(size[T]()-k)
	c.CF = neg(r)
	c.OF = neg(r ^ r<<1)
	return r
}

func Rcl[T Word](c *CPU, a T, n uint8) T {
	k := uint(n&31) % (size[T]() + 1)
	for range k {
		cf := neg(a)
		a = a<<1 | T(bit(c.CF))
		c.CF = cf
	}
	if k != 0 {
		c.OF = neg(a) != c.CF
	}
	return a
}

func Rcr[T Word](c *CPU, a T, n uint8) T {
	k := uint(n&31) % (size[T]() + 1)
	for range k {
		c.OF = neg(a) != c.CF
		cf := a&1 != 0
		a = a>>1 | T(bit(c.CF))<<(size[T]()-1)
		c.CF = cf
	}
	return a
}

// Bit tests: bt, and the value with the bit set or cleared for bts and btr.
func Bt[T Word](c *CPU, a T, n uint32) {
	c.CF = a>>(uint(n)%size[T]())&1 != 0
}
func Bts[T Word](c *CPU, a T, n uint32) T {
	Bt(c, a, n)
	return a | 1<<(uint(n)%size[T]())
}
func Btr[T Word](c *CPU, a T, n uint32) T {
	Bt(c, a, n)
	return a &^ (1 << (uint(n) % size[T]()))
}

// Multiplication leaves ZF, SF, PF and AF undefined on the 386; they are set
// from the low half here, like the emulator the oracle runs on.
func Mul[T Word](c *CPU, b T) {
	r := uint64(acc[T](c)) * uint64(b)
	c.setPair(size[T](), r)
	szp(c, T(r))
	c.CF, c.AF = r>>size[T]() != 0, false
	c.OF = c.CF
}

func Imul[T Word](c *CPU, b T) {
	c.setPair(size[T](), uint64(signed(acc[T](c))*signed(b)))
	Imul2(c, T(c.EAX), 1) // flags of the low half
	c.CF = c.pairSigned(size[T]()) != signed(acc[T](c))
	c.OF = c.CF
}

// Imul2 is the form with two or three operands.
func Imul2[T Word](c *CPU, a, b T) T {
	p := signed(a) * signed(b)
	r := T(p)
	szp(c, r)
	c.CF, c.AF = p != signed(r), false
	c.OF = c.CF
	return r
}

func acc[T Word](c *CPU) T { return T(c.EAX) }

// pair is AX, DX:AX or EDX:EAX, by the operand size.
func (c *CPU) pair(n uint) uint64 {
	switch n {
	case 8:
		return uint64(c.AX())
	case 16:
		return uint64(c.DX())<<16 | uint64(c.AX())
	}
	return uint64(c.EDX)<<32 | uint64(c.EAX)
}

func (c *CPU) pairSigned(n uint) int64 {
	k := 64 - 2*n
	return int64(c.pair(n)<<k) >> k
}

func (c *CPU) setPair(n uint, v uint64) {
	switch n {
	case 8:
		c.SetAX(uint16(v))
	case 16:
		c.SetAX(uint16(v))
		c.SetDX(uint16(v >> 16))
	default:
		c.EAX, c.EDX = uint32(v), uint32(v>>32)
	}
}

func Div[T Word](c *CPU, b T) {
	if b == 0 {
		panic("x86: divide by zero")
	}
	n, a := size[T](), c.pair(size[T]())
	q, r := a/uint64(b), a%uint64(b)
	if q>>n != 0 {
		panic("x86: divide overflow")
	}
	c.setPair(n, uint64(T(r))<<n|q)
}

func Idiv[T Word](c *CPU, b T) {
	if b == 0 {
		panic("x86: divide by zero")
	}
	n, a := size[T](), c.pairSigned(size[T]())
	q, r := a/signed(b), a%signed(b)
	if q != signed(T(q)) {
		panic("x86: divide overflow")
	}
	c.setPair(n, uint64(T(r))<<n|uint64(T(q)))
}

// decimal adjustments
func (c *CPU) Daa() { c.adjust(false) }
func (c *CPU) Das() { c.adjust(true) }

func (c *CPU) adjust(sub bool) {
	al, cf := c.AL(), c.CF
	low, high := al&0x0F > 9 || c.AF, al > 0x99 || cf
	d := uint8(0)
	if low {
		d = 6
	}
	if high {
		d += 0x60
	}
	c.CF, c.AF = high, low
	if sub {
		c.CF = high || low && al < 6
		d = -d
	}
	c.SetAL(al + d)
	szp(c, c.AL())
}

func (c *CPU) Aam(b uint8) {
	al := c.AL()
	c.SetAH(al / b)
	c.SetAL(Logic(c, al%b))
}
func (c *CPU) Aad(b uint8) {
	al := c.AL() + c.AH()*b
	c.SetAH(0)
	c.SetAL(Logic(c, al))
}

// String instructions. src and dst are segment bases, n the element size in
// bytes; the generator writes the loops of the rep forms that test ZF.
func (c *CPU) step(n uint32) uint32 {
	if c.DF {
		return -n
	}
	return n
}

func (c *CPU) read(a, n uint32) uint32 {
	switch n {
	case 1:
		return uint32(c.R8(a))
	case 2:
		return uint32(c.R16(a))
	}
	return c.R32(a)
}

func (c *CPU) write(a, n, v uint32) {
	switch n {
	case 1:
		c.W8(a, uint8(v))
	case 2:
		c.W16(a, uint16(v))
	default:
		c.W32(a, v)
	}
}

func (c *CPU) Movs(n, src uint32) {
	c.write(c.ESB+c.EDI, n, c.read(src+c.ESI, n))
	c.ESI += c.step(n)
	c.EDI += c.step(n)
}
func (c *CPU) Stos(n uint32) { c.write(c.ESB+c.EDI, n, c.EAX); c.EDI += c.step(n) }
func (c *CPU) Lods(n, src uint32) {
	v := c.read(src+c.ESI, n)
	switch n {
	case 1:
		c.SetAL(uint8(v))
	case 2:
		c.SetAX(uint16(v))
	default:
		c.EAX = v
	}
	c.ESI += c.step(n)
}
func (c *CPU) compare(a, b, n uint32) {
	switch n {
	case 1:
		Sub(c, uint8(a), uint8(b), false)
	case 2:
		Sub(c, uint16(a), uint16(b), false)
	default:
		Sub(c, a, b, false)
	}
}
func (c *CPU) Scas(n uint32) { c.compare(c.EAX, c.read(c.ESB+c.EDI, n), n); c.EDI += c.step(n) }
func (c *CPU) Cmps(n, src uint32) {
	c.compare(c.read(src+c.ESI, n), c.read(c.ESB+c.EDI, n), n)
	c.ESI += c.step(n)
	c.EDI += c.step(n)
}
func (c *CPU) Outs(n, src uint32) {
	c.OutN(c.DX(), n, c.read(src+c.ESI, n))
	c.ESI += c.step(n)
}

// OutN writes a word or dword to consecutive byte ports.
func (c *CPU) OutN(port uint16, n, v uint32) {
	for i := range n {
		c.Out(port+uint16(i), uint8(v>>(8*i)))
	}
}
