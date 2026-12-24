package port

// A lamp's record.
const (
	lampOn     = 0x00 // a bit for each player
	lampLit    = 0x01 // what is seen, 0 or FFh
	lampBlinks = 0x02 // bit 0: for a moment, bit 1: until it is put out
	lampLeft   = 0x03 // frames until it changes,
	lampRate   = 0x04 // and between changes
	lampOnToo  = 0x05 // as lampOn
	lampNext   = 0x10 // of a group that blinks together
)

// Variables of lamps that blink for a moment, from vars.
const (
	blinkLamp  = 0x17B2 // this one now,
	blinkCount = 0x17B6 // for so many frames
	blinkTop   = 0x17B8 // of the stack of the others: a count and a lamp each

	groupBlink = 0x181C // the same for groups of lamps
	groupCount = 0x1820
	groupTop   = 0x1822

	blinkBottom = 0xE2FA
	groupBottom = 0xE364
	blinkSize   = 6

	slowBlink = 8 // frames between changes
)

// blink lets a lamp blink for some frames, unless it does already (2ECCEh).
func (g *Game) blink(lamp uint32, frames uint16) {
	flags := g.d8(lamp + lampBlinks)
	g.p8(lamp+lampBlinks, flags|1)
	if flags&1 != 0 {
		return
	}
	v := g.vars()
	top := g.d32(v + blinkTop)
	g.p16(top, frames)
	g.p32(top+2, lamp)
	g.p32(v+blinkTop, top+blinkSize)
}

// blinkLamps goes on with it, one lamp after the other (2ED20h).
func (g *Game) blinkLamps() {
	v := g.vars()
	lamp := g.d32(v + blinkLamp)
	if lamp == 0 {
		if top := g.d32(v+blinkTop) - blinkSize; top != blinkBottom-blinkSize {
			g.p32(v+blinkLamp, g.d32(top+2))
			g.p16(v+blinkCount, g.d16(top))
			g.p32(v+blinkTop, top)
		}
		return
	}
	n := g.d16(v + blinkCount)
	if n == 0 {
		g.p32(v+blinkLamp, 0)
		g.p8(lamp+lampBlinks, g.d8(lamp+lampBlinks)&^1)
		return
	}
	lit := uint8(0xFF)
	if n&2 != 0 {
		lit = 0
	}
	g.p8(lamp+lampLit, lit)
	g.p16(v+blinkCount, n-1)
}

// light switches the player's bit of a lamp on and tells whether it was.
func (g *Game) light(lamp uint32) bool {
	bit := g.playerMask()
	was := g.d8(lamp + lampOn)
	g.p8(lamp+lampOn, was|bit)
	return was&bit != 0
}

// blinkGroups does what blinkLamps does for lamps that blink together. They go
// out in the end (2EDD8h).
func (g *Game) blinkGroups() {
	v := g.vars()
	group := g.d32(v + groupBlink)
	if group == 0 {
		if top := g.d32(v+groupTop) - blinkSize; top != groupBottom-blinkSize {
			g.p32(v+groupBlink, g.d32(top+2))
			g.p16(v+groupCount, g.d16(top))
			g.p32(v+groupTop, top)
		}
		return
	}
	n := g.d16(v + groupCount)
	if n == 0 {
		const blinking = 0x04 // bit 0
		g.p32(v+groupBlink, 0)
		g.p8(group+blinking, g.d8(group+blinking)&^1)
		mask := g.playerMask()
		for l := g.d32(group); l != 0; l = g.d32(l + lampNext) {
			g.p8(l+lampOn, g.d8(l+lampOn)&^mask)
			g.p8(l+lampOnToo, g.d8(l+lampOnToo)&^mask)
			g.p8(l+lampBlinks, g.d8(l+lampBlinks)&^1)
		}
		return
	}
	lit := uint8(0xFF)
	if n&2 != 0 {
		lit = 0
	}
	for l := g.d32(group); l != 0; l = g.d32(l + lampNext) {
		g.p8(l+lampLit, lit)
	}
	g.p16(v+groupCount, n-1)
}

// signal lets a lamp blink until darken puts it out.
func (g *Game) signal(lamp uint32) {
	g.p8(lamp+lampOn, g.d8(lamp+lampOn)|g.playerMask())
	g.p8(lamp+lampBlinks, g.d8(lamp+lampBlinks)|2)
	g.p8(lamp+lampLeft, 0)
	g.p8(lamp+lampRate, slowBlink)
}

func (g *Game) darken(lamp uint32) {
	g.p8(lamp+lampOn, g.d8(lamp+lampOn)&^g.playerMask())
	g.p8(lamp+lampBlinks, g.d8(lamp+lampBlinks)&^2)
	g.p8(lamp+lampLit, 0xFF)
	g.p8(lamp+lampLeft, 0)
	g.p8(lamp+lampRate, 0)
}

// playerMask is the bit of the player whose turn it is.
func (g *Game) playerMask() uint8 { return g.d8(g.vars() + playerMask) }
