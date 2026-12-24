package port

// Variables of the keys, from vars.
const (
	keyNudgeRight = 0xE7E // pushes the table to the left
	keyNudgeUp    = 0xE7F
	keyNudgeLeft  = 0xEFE
	keyLeft1      = 0xE70
	keyLeft2      = 0xE63
	keyRight1     = 0xE7C
	keyRight2     = 0xEE3

	nudgeX      = 0xD46 // how far the table is pushed, 100h is a pixel
	nudgeY      = 0xD48
	tiltPerPush = 0xE3E

	nudgeNew   = 0x2A76 // bits of the nudges that were not held before
	nudgeHeld  = 0x2A77
	tiltCount  = 0x2A78
	leftOn     = 0x2A7B
	rightOn    = 0x2A7C
	leftUp     = 0x2A7D // a flipper is at its end
	rightUp    = 0x2A7E
	flippersOn = 0x2A7F

	soundsMade = 0x1053E // leftUp and rightUp when a sound was last made
	soundUp    = 0x1004C
	soundDown  = 0x10066
)

// controls moves the table by nudges and the flippers by their keys, and
// counts towards a tilt (144ADh).
func (g *Game) controls() {
	const (
		away   = 600
		home   = 200
		far    = 1000
		maxPut = 200 // of the tilt counter
	)
	v := g.vars()
	fresh, held := g.d8(v+nudgeNew)|7, g.d8(v+nudgeHeld)
	hold := func(bit uint8) {
		if held&bit != 0 {
			fresh &^= bit
		}
		held |= bit
	}
	// set stores the speed of a push and how far it is.
	set := func(speed, place uint32, s, at int16) {
		g.p16(v+speed, uint16(s))
		g.p16(v+place, uint16(at))
	}

	at := g.s16(v + nudgeY)
	if g.d8(v+keyNudgeUp) != 0 {
		hold(1)
		if at += away; at >= far {
			set(pushY, nudgeY, 0, far)
			g.p8(v+keyNudgeUp, 0)
		} else {
			set(pushY, nudgeY, away, at)
		}
	} else {
		held &^= 1
		if at -= home; at < 0 {
			set(pushY, nudgeY, 0, 0)
		} else {
			set(pushY, nudgeY, -home, at)
		}
	}
	g.p16(v+shiftY, uint16(g.s16(v+nudgeY)>>8))

	at = g.s16(v + nudgeX)
	still := false
	switch {
	case g.d8(v+keyNudgeRight) != 0:
		hold(2)
		if at -= away; at <= -far {
			set(pushX, nudgeX, 0, -far)
			g.p8(v+keyNudgeRight, 0)
		} else {
			set(pushX, nudgeX, -away, at)
		}
	case g.d8(v+keyNudgeLeft) != 0:
		hold(4)
		if at += away; at >= far {
			set(pushX, nudgeX, 0, far)
			g.p8(v+keyNudgeLeft, 0)
		} else {
			set(pushX, nudgeX, away, at)
		}
	default:
		held &^= 6
		still = at == 0
		if at >= home || at < 0 && at+home >= 0 {
			// the original meant to stop here only at the end
			step := int16(home)
			if at > 0 {
				step = -home
			}
			set(pushX, nudgeX, 0, at+step)
		} else if at > 0 {
			set(pushX, nudgeX, -home, at-home)
		} else if at < 0 {
			set(pushX, nudgeX, home, at+home)
		}
	}
	if !still {
		g.p16(v+shiftX, uint16(g.s16(v+nudgeX)>>8))
	}
	g.p8(v+nudgeNew, fresh)
	g.p8(v+nudgeHeld, held)

	g.p8(v+leftOn, g.d8(v+keyLeft1)|g.d8(v+keyLeft2))
	g.p8(v+rightOn, g.d8(v+keyRight1)|g.d8(v+keyRight2))
	const unused = 3
	for f := g.d32(v + flippers); g.d8(f) != 0; f += flipperStates {
		if g.d8(f) != unused {
			g.moveFlipper(f)
		}
	}
	if g.d8(v+frozen) != 0 {
		return
	}
	count := g.d16(v + tiltCount)
	if fresh&held != 0 {
		if count += g.d16(v + tiltPerPush); count >= maxPut {
			g.p8(v+tilted, 0xFF)
		}
	}
	if count != 0 {
		count--
	}
	g.p16(v+tiltCount, count)
}

// moveFlipper turns a flipper towards its end or back. Left ones turn from -1
// down, right ones from 0 up.
func (g *Game) moveFlipper(f uint32) {
	v := g.vars()
	left := g.s16(f+flipperRight) != 0
	key, up := uint32(rightOn), uint32(rightUp)
	speed, end, at := g.s16(f+flipperSpeed), g.s16(f+flipperEnd), g.s16(f+flipperTurn)
	gain, most := g.s16(f+flipperGain), g.s16(f+flipperFast)
	back, fall := g.s16(f+flipperReturn), g.s16(f+flipperFall)
	if left {
		key, up = leftOn, leftUp
		speed, end, at, most, fall = -speed, ^end, ^at, -most, -fall
	}
	pressed := g.d8(v+flippersOn) != 0 && g.d8(v+key) != 0
	if pressed {
		at += g.perFrame(speed)
	} else {
		at += speed
	}
	switch {
	case at < 0:
		at, speed = 0, 0
		if !pressed {
			g.p8(v+up, 0)
		}
	case pressed && at >= end:
		at, speed = end, 0
		g.p8(v+up, 0xFF)
	case pressed:
		speed = min(speed+gain, most)
	case at > end:
		at, speed = end, 0
	default:
		speed = max(speed-back, fall)
	}
	if left {
		at, speed = ^at, -speed
	}
	g.p16(f+flipperSpeed, uint16(speed))
	g.p16(f+flipperTurn, uint16(at))
	g.p16(f+flipperNow, uint16(at>>6))
}

// flipperSounds plays an effect when a flipper reaches its end or leaves it
// (104A5h).
func (g *Game) flipperSounds() {
	for i := range uint32(2) {
		was, is := g.d8(soundsMade+i), g.d8(g.vars()+leftUp+i)
		if was == is {
			continue
		}
		if int8(was-is) < 0 {
			g.sound(soundDown)
		} else {
			g.sound(soundUp)
		}
		g.p8(soundsMade+i, is)
	}
}

// restFlippers moves the flippers while no ball is in play, four times a
// frame as with one (1048Bh).
func (g *Game) restFlippers() {
	for range 4 {
		g.controls()
	}
	g.flipperSounds()
}
