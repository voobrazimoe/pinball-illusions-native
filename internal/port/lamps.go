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

// More of a lamp's record.
const (
	lampNotDrawn = 0x04 // flags in lampBlinks,
	lampLarge    = 0x08 // it has a target's picture
	lampX        = 0x14 // of that
	lampY        = 0x18
	lampNumber   = 0x1C
)

// The lamps of a table are in groups, for each of which there is a record.
const (
	groupLamps  = 0x00 // the first one
	groupFlags  = 0x04 // bit 0: it blinks, bit 1: nothing happens when all are lit
	groupReward = 0x06 // for when they are

	lampGroups = 0x28DE // from vars: a list of the groups, and before it one of
	//                     those whose lit lamps the flippers move on
	lampNo     = 0x16AC // of the lamp before the one that is next,
	lampGroup  = 0x16AE // and the place of its group in the list
	lampSeen   = 0x16B2 // what each lamp shows, 0 or FFh
	moveRight  = 0x2A7B // a flipper's key was pressed
	moveLeft   = 0x2A7C
	lampsMoved = 0x2A7A

	groupFrames = 16
)

// switchLamp has a lamp drawn, lit or dark (28FBAh, 28FF8h).
func (g *Game) switchLamp(lamp uint32, lit bool) {
	no := uint32(g.d16(lamp + lampNumber))
	if g.d8(lamp+lampBlinks)&lampLarge != 0 {
		if no *= 2; lit {
			no--
		}
		g.drawPicture(no, g.d32(lamp+lampX), g.d32(lamp+lampY))
		return
	}
	value := uint8(0)
	if lit {
		value = 0xFF
	}
	g.p8(lampWanted+no, value)
}

// lamps switches lamps on and off, from group to group: a frame looks at 32
// and the rest of a group, and changes up to 8 (2EF7Ah).
func (g *Game) lamps() {
	v := g.vars()
	player := g.d16(v+playerBit) & 31
	list, no := g.d32(v+lampGroup), g.d16(v+lampNo)
	const lamps = 32
	changes := 8
	seen := 0
groups:
	for {
		g.p16(v+lampNo, no)
		if seen > lamps {
			break
		}
		group := g.d32(list)
		if group == 0 {
			list, no = g.d32(v+lampGroups), 0xFFFF
			g.p16(v+lampNo, no)
			if group = g.d32(list); group == 0 {
				break
			}
		}
		g.p32(regBall, group)
		all := true
		for lamp := g.d32(group + groupLamps); lamp != 0; lamp = g.d32(lamp + lampNext) {
			no++
			if g.d8(lamp+lampBlinks)&2 != 0 {
				all = false
				left := g.d8(lamp+lampLeft) - 1
				if int8(left) < 0 {
					g.p8(lamp+lampLit, ^g.d8(lamp+lampLit))
					left = g.d8(lamp + lampRate)
				}
				g.p8(lamp+lampLeft, left)
			}
			on := g.d8(lamp+lampLit) != 0 && (g.d8(lamp+lampOn)|g.d8(lamp+lampOnToo))>>player&1 != 0
			all = all && on
			at := index(v+lampSeen, int(int16(no)), 1)
			if on != (g.d8(at) != 0) {
				if on {
					g.p8(at, 0xFF)
				} else {
					g.p8(at, 0)
				}
				if g.d8(lamp+lampBlinks)&lampNotDrawn == 0 {
					g.switchLamp(lamp, on)
				}
				if changes--; changes == 0 {
					break groups
				}
			}
			seen++
		}
		list += 4
		if flags := g.d8(group + groupFlags); all && flags&2 == 0 {
			g.p8(group+groupFlags, flags|1)
			if flags&1 == 0 {
				g.showAny(g.d32(group + groupReward))
				g.blinkGroup(group)
			}
		}
	}
	g.p32(v+lampGroup, list)
	g.moveLamps()
}

// blinkGroup lets the lamps of a group blink together (2EF17h).
func (g *Game) blinkGroup(group uint32) {
	v := g.vars()
	top := g.d32(v + groupTop)
	g.p16(top, groupFrames)
	g.p32(top+2, group)
	g.p32(v+groupTop, top+blinkSize)
	for l := g.d32(group); l != 0; l = g.d32(l + lampNext) {
		g.p8(l+lampBlinks, g.d8(l+lampBlinks)|1)
	}
}

// moveLamps moves the lit lamps of some groups on by one when a flipper is
// used.
func (g *Game) moveLamps() {
	v := g.vars()
	if g.d8(v+moveLeft)|g.d8(v+moveRight) == 0 {
		g.p8(v+lampsMoved, 0)
		return
	}
	if g.d8(v+lampsMoved) != 0 {
		return
	}
	g.p8(v+lampsMoved, 0xFF)
	for at := g.d32(v+lampGroups) - 4; g.d32(at) != 0; at -= 4 {
		lamp := g.d32(g.d32(at))
		first := g.d8(lamp)
		for next := g.d32(lamp + lampNext); next != 0; next = g.d32(lamp + lampNext) {
			g.p8(lamp, g.d8(next))
			lamp = next
		}
		g.p8(lamp, first)
	}
}
