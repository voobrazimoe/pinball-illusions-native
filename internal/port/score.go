package port

// Variables of the rules, from vars.
const (
	playerBit    = 0xD72 // the number of the player's bit in a lamp or award,
	playerMask   = 0xD74 // and the bit
	playerRecord = 0xD76 // address of the score, 8 bytes, and the bonus after it

	showList  = 0x2A1E // 64 scripts to run, in a ring
	showNext  = 0x2A1A // where the next one goes
	showNow   = 0x2A1C
	scoreMade = 0x2F35B // a variable of the program: there were points
)

// Of such a number of 12 decimal digits the high four bytes come first, but
// the bytes in each half are in the PC's order. The low two are not used.
var decimalBytes = [...]uint32{4, 3, 2, 1, 8, 7}

// addDecimal adds the number that ends at from to the one that ends at to.
func (g *Game) addDecimal(to, from uint32) {
	carry := uint8(0)
	for _, i := range decimalBytes {
		a, b := g.d8(to-i), g.d8(from-i)
		low := a&15 + b&15 + carry
		high := a>>4 + b>>4
		if low > 9 {
			low -= 10
			high++
		}
		carry = 0
		if high > 9 {
			high -= 10
			carry = 1
		}
		g.p8(to-i, high<<4|low)
	}
}

// subDecimal subtracts it and tells whether that went below zero.
func (g *Game) subDecimal(to, from uint32) bool {
	borrow := uint8(0)
	for _, i := range decimalBytes {
		a, b := g.d8(to-i), g.d8(from-i)
		low := a&15 - b&15 - borrow
		high := a>>4 - b>>4
		if low > 9 {
			low += 10
			high--
		}
		borrow = 0
		if high > 9 {
			high += 10
			borrow = 1
		}
		g.p8(to-i, high<<4|low)
	}
	return borrow != 0
}

// record is that of the player whose turn it is.
func (g *Game) record() uint32 { return g.d32(g.vars() + playerRecord) }

// addScore gives the player the points that end at end (2FD11h).
func (g *Game) addScore(end uint32) {
	g.p8(scoreMade, 0xFF)
	g.addDecimal(g.record()+8, end)
}

// addPoints gives the points before end to the bonus, and those before them to
// the score (2FBBFh).
func (g *Game) addPoints(end uint32) {
	g.p8(scoreMade, 0xFF)
	to := g.record()
	g.addDecimal(to+16, end)
	g.addDecimal(to+8, end-8)
}

// show queues a script (2FE8Eh).
func (g *Game) show(script uint32) {
	v := g.vars()
	n := g.d16(v + showNext)
	at := g.d32(v+showList) + 4*uint32(n)
	g.p32(at, script)
	g.p32(at+4, 0)
	g.p16(v+showNext, (n+1)&63)
}

// showAny is show, unless there is none.
func (g *Game) showAny(script uint32) {
	if script != 0 {
		g.show(script)
	}
}

// effect plays or starts what the record at a is about (3007Ah).
func (g *Game) effect(a uint32) {
	switch g.d8(a) & 7 {
	case 2:
		g.sound(a)
	case 4:
		g.p32(regA0, a)
		g.original(0x2F85C)
	case 5:
		g.p32(regA0, a)
		g.original(0x9F88)
	}
}

func (g *Game) effectAny(a uint32) {
	if a != 0 {
		g.effect(a)
	}
}
