package port

// Stacks grow down from these variables of the program.
const (
	redrawBottom = 0xF920
	raiseBottom  = 0xFA24
	holesBottom  = 0xFA48
)

// targets does what targets and holes need in each frame (30784h).
func (g *Game) targets() {
	g.redrawTarget()
	g.targetLights()
	g.holes()
	g.raiseBanks()
}

// redrawTarget has the next drop target drawn that went down or came up
// (3086Dh).
func (g *Game) redrawTarget() {
	v := g.vars()
	top := g.d32(v + redrawTop)
	if top == redrawBottom {
		return
	}
	g.p32(v+redrawTop, top+6)
	if t := g.d32(top + 2); g.d16(top) == 1 {
		g.setDrop(t, g.d8(t+dropDown))
	}
}

// targetLights lights the targets that were hit for some frames (308E7h).
func (g *Game) targetLights() {
	const (
		lights     = 0x28DA // from vars: a list of offsets from itself
		lightAt    = 0x16   // the record of the picture, after a counter
		lightAfter = 2      // frames
	)
	base := g.d32(g.vars() + lights)
	at := base
	for {
		offset := g.s16(at)
		at += 2
		if offset == 0 {
			break
		}
		t := index(base, int(offset), 1)
		n := g.d8(t)
		switch {
		case n == 0:
			continue
		case n > 0x7F: // it was hit
			g.p8(t, lightAfter)
		default:
			n--
			if g.p8(t, n); n != 0 {
				continue
			}
		}
		if light := g.d32(t + lightAt); light != 0 {
			g.setTarget(light, n)
		}
	}
	g.p32(regBall, at)
}

// More of a hole's record, and variables of the holes from vars.
const (
	holeTimer  = 0x04 // frames until it lets the ball go, or below 0
	holeX      = 0x06 // where that comes out,
	holeY      = 0x08
	holeSpeedX = 0x0A // how fast,
	holeSpeedY = 0x0C
	holeLayer  = 0x0E // and on which layer: 0 the table, 1 the ramps
	holeSound  = 0x10 // while it waits
	holeLight  = 0x30 // that blinks then

	holeNow = 0x2A68

	holeOpens = 0x100E8 // an effect
)

// holes lets the balls out that are in holes, one after the other. A ball can
// come out of another hole than it went into (30996h).
func (g *Game) holes() {
	v := g.vars()
	h := g.d32(v + holeNow)
	if h == 0 {
		top := g.d32(v + holeEvents)
		if top == holesBottom {
			return
		}
		g.p32(v+holeEvents, top+4)
		h = g.d32(top)
		wait := uint16(76)
		if g.d32(g.holeOut(h)+holeLight) == 0 {
			wait = 0xFFCE // -50
		}
		g.p16(h+holeTimer, wait)
		g.p32(v+holeNow, h)
		return
	}
	other := g.d8(h+holeFlags)&2 != 0
	out := g.holeOut(h)
	free := func() ball {
		g.p32(v+holeNow, 0)
		b := g.holeBall(h)
		b.p8(ballStuck, b.d8(ballStuck)&^0x80)
		if other {
			g.off(h+holeFlags, 2)
		}
		g.p8(h+holeBall, 0)
		return b
	}
	n := g.s16(h + holeTimer)
	if n < 0 {
		n++
		g.p16(h+holeTimer, uint16(n))
		if n == 0 {
			g.throwOut(free(), out)
		}
		return
	}
	n--
	g.p16(h+holeTimer, uint16(n))
	if n == 0 {
		if !other {
			g.effect(holeOpens)
		}
		free()
	}
	const throws, blinks = 60, 50
	switch {
	case n == throws:
		g.throwOut(g.holeBall(h), out)
	case n >= 0 && n < blinks:
		// for a ball that comes out where it went in, the original looks for
		// the sound in a wrong place and finds none
		if s := g.d32(out + holeSound); n&7 == 0 && other && s != 0 {
			g.sound(s)
		}
		g.setTarget(g.d32(out+holeLight), uint8(n&4))
	}
}

// holeOut is the hole that a ball in h comes out of.
func (g *Game) holeOut(h uint32) uint32 {
	if g.d8(h+holeFlags)&2 != 0 {
		return g.d32(h + holeTarget)
	}
	return h
}

func (g *Game) holeBall(h uint32) ball {
	b := ball{g, g.d32(index(g.vars()+ballByID, int(g.d8(h+holeBall)), 4))}
	g.p32(regBall, b.a)
	return b
}

// throwOut puts a ball where it comes out of a hole.
func (g *Game) throwOut(b ball, h uint32) {
	x, y := g.s16(h+holeX), g.s16(h+holeY)
	b.p16(ballX, x)
	b.p16(ballY, y)
	b.p32(ballExactX, uint32(int32(x)<<10))
	b.p32(ballExactY, uint32(int32(y)<<10))
	b.p16(ballSpeedX, b.s16(ballSpeedX)&0xFF+g.s16(h+holeSpeedX))
	b.p16(ballSpeedY, b.s16(ballSpeedY)&0xFF+g.s16(h+holeSpeedY))
	g.toLayer(b, g.d16(h+holeLayer) == 1)
}

// raiseBanks brings banks of drop targets up again after a while, one bank
// after the other (30799h).
func (g *Game) raiseBanks() {
	const (
		raiseBank  = 0x2AD4
		raiseWait  = 0x2AD8
		raiseAfter = 100
	)
	v := g.vars()
	n := g.d16(v + raiseWait)
	if n == 0 {
		if top := g.d32(v + raiseTop); top != raiseBottom {
			g.p16(v+raiseWait, raiseAfter)
			g.p32(v+raiseBank, g.d32(top))
			g.p32(v+raiseTop, top+4)
		}
		return
	}
	n--
	if g.p16(v+raiseWait, n); n != 0 {
		return
	}
	for t := g.d32(g.d32(v + raiseBank)); t != 0; t = g.d32(t + dropNext) {
		g.p8(t+dropDown, 0)
		g.redraw(t)
	}
}

// redraw puts a drop target onto the stack of redrawTarget.
func (g *Game) redraw(t uint32) {
	v := g.vars()
	top := g.d32(v+redrawTop) - 6
	g.p32(top+2, t)
	g.p16(top, 1)
	g.p32(v+redrawTop, top)
}
