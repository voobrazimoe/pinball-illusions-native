package port

// A zone of a table: a rectangle and what the ball does there. The list ends
// with a negative number.
const (
	zoneSize   = 0x0E
	zoneKind   = 0x08
	zoneRecord = 0x0A

	ballZones    = 0x64 // the zones of the ball's layer,
	ballTriggers = 0x60 // and what its surfaces from 20h on do
	ballID       = 0x0A
	ballLane     = 0x68 // the lane that the ball is in, or 0
	ballNew      = 0x0B
)

// The kinds of zones.
const (
	zoneStart = iota // the way into the table
	zoneLane
	zoneUp // onto the ramps
	zoneDown
	zoneHole
)

const (
	newBall    = 0xD2F // a ball has not been in play
	ballNumber = 0xD36
	lastBall   = 0xE38
	launched   = 0xD3C
	relaunched = 0xD3D
	ballScript = 0x2912
	lastScript = 0x2916
	holesFull  = 0x2A6C

	holeEffect = 0x100CE
)

// zones looks where the balls are (2C1DAh).
func (g *Game) zones() {
	v := g.vars()
	n := int(g.d16(v + ballCount))
	for i := range n {
		b := ball{g, g.d32(index(v+ballList, i, 4))}
		g.p32(regBall, b.a) // the last one stays there
		if b.d8(ballGone) != 0 || !g.zonesOf(b) {
			g.leaveLane(b)
		}
	}
	g.p16(v+ballsLeft, 0)
}

// zonesOf does what the first zone with the ball is for. The ball has left the
// others, which wait for the next then. It tells whether there was a zone.
func (g *Game) zonesOf(b ball) bool {
	x, y := uint16(b.s16(ballX)+8), uint16(b.s16(ballY)+8)
	leave := func(z uint32) {
		if r := g.d32(z + zoneRecord); g.d16(z+zoneKind) <= zoneLane && g.d8(r) == b.d8(ballID) {
			g.p8(r, 0)
		}
	}
	z := b.d32(ballZones)
	for ; ; z += zoneSize {
		if g.s16(z) < 0 {
			return false
		}
		if x >= g.d16(z) && y >= g.d16(z+2) && x <= g.d16(z+4) && y <= g.d16(z+6) {
			break
		}
		leave(z)
	}
	r := g.d32(z + zoneRecord)
	switch g.d16(z + zoneKind) {
	case zoneStart:
		g.enterTable(b, r)
	case zoneLane:
		g.enterLane(b, r)
	case zoneUp:
		g.leaveLane(b)
		g.toLayer(b, true)
	case zoneDown:
		g.leaveLane(b)
		g.toLayer(b, false)
	case zoneHole:
		g.enterHole(b, r)
	}
	for z += zoneSize; g.s16(z) >= 0; z += zoneSize {
		if g.d16(z+zoneKind) != zoneHole {
			leave(z)
		} else if r := g.d32(z + zoneRecord); g.d8(r+holeBall) == b.d8(ballID) {
			g.p8(r+holeBall, 0)
		}
	}
	return true
}

func (g *Game) leaveLane(b ball) {
	if lane := b.d32(ballLane); lane != 0 {
		g.p8(lane, 0)
		b.p32(ballLane, 0)
	}
}

// A lane's record. It starts with the ball that is in it.
const (
	laneEffect = 0x02
	laneScript = 0x06
	laneLamp   = 0x0A
	lanePoints = 0x1E // the end of the points when its lamp was off,
	laneMore   = 0x26 // and when it was on
)

func (g *Game) enterLane(b ball, r uint32) {
	b.p32(ballLane, r)
	if g.d8(r) != 0 {
		return
	}
	g.p8(r, b.d8(ballID))
	g.passLane(r)
}

func (g *Game) passLane(r uint32) {
	g.lightFor(g.d32(r+laneLamp), r+lanePoints, r+laneMore)
	g.effectAny(g.d32(r + laneEffect))
	g.showAny(g.d32(r + laneScript))
}

// lightFor gives the points for a lamp and lights it.
func (g *Game) lightFor(lamp, points, more uint32) {
	const long, short = 12, 8
	if lamp != 0 {
		if g.light(lamp) {
			g.blink(lamp, short)
			g.addScore(more)
			return
		}
		g.blink(lamp, long)
	}
	g.addPoints(points)
}

// enterTable: the ball comes from the plunger and is in play now.
func (g *Game) enterTable(b ball, r uint32) {
	if b.d8(ballID) != g.d8(r) {
		v := g.vars()
		if g.d8(v+newBall) != 0 {
			script := uint32(ballScript)
			if g.d16(v+lastBall) != g.d16(v+ballNumber) {
				script = lastScript
			}
			g.show(g.d32(v + script))
		}
		g.p16(v+tiltCount, 0)
		g.p8(v+newBall, 0)
		g.p8(r, b.d8(ballID))
		g.p8(v+launched, 0)
		g.p8(v+relaunched, 0)
		b.p8(ballNew, 0)
		g.passLane(r)
	}
	g.leaveLane(b)
}

// A hole's record.
const (
	holeBall   = 0x01 // the ball in it
	holeKeeps  = 0x02 // it keeps the ball
	holeCount  = 0x03
	holeScript = 0x14
	holePoints = 0x2C // the end of them
	holeLamp   = 0x2C
)

func (g *Game) enterHole(b ball, r uint32) {
	const held = 0x80
	if b.d8(ballStuck)&held != 0 || g.d8(r+holeBall) != 0 {
		return
	}
	if g.d8(r+holeKeeps) != 0 {
		v := g.vars()
		if lamp := g.d32(r + holeLamp); lamp != 0 {
			g.p8(lamp, g.d8(lamp)|g.playerMask())
			r = lamp // as in the original, on the Amiga too
		}
		g.p8(r+holeCount, g.d8(r+holeCount)+1)
		g.p16(v+holesFull, g.d16(v+holesFull)+1)
	}
	g.p8(r+holeBall, b.d8(ballID))
	b.p8(ballStuck, b.d8(ballStuck)|held)
	g.addPoints(r + holePoints)
	g.effect(holeEffect)
	g.showAny(g.d32(r + holeScript))
}

// The kinds of triggers, the first word of each.
const (
	triggerTarget = iota
	triggerDrop   // a target that goes down
	triggerRamp
)

// triggers does what the surfaces that the balls hit are for (2C7FCh).
func (g *Game) triggers() {
	v := g.vars()
	n := int(g.d16(v + ballCount))
	for i := range n {
		b := ball{g, g.d32(index(v+ballList, i, 4))}
		g.p32(regBall, b.a)
		no := b.s16(ballZone)
		if b.d8(ballGone) != 0 || no < 0 {
			continue
		}
		t := g.d32(b.d32(ballTriggers) + 4*uint32(no))
		if t == 0 {
			continue
		}
		switch g.d16(t) {
		case triggerTarget:
			g.hitTarget(t, no)
		case triggerDrop:
			g.dropTarget(t)
		case triggerRamp:
			g.throwBall(b, t)
		}
	}
	g.p16(v+ballsLeft, 0)
}

// A target's record.
const (
	targetTimer  = 0x02 // frames until it can be hit again
	targetLamp   = 0x04
	targetEffect = 0x08
	targetGroup  = 0x0C
	targetScript = 0x10

	groupPoints = 0x12
	groupMore   = 0x1A
	groupScript = 0x1A
)

func (g *Game) hitTarget(t uint32, no int16) {
	const (
		timed = 0x20 // the numbers below have a timer
		wait  = 6
	)
	if no < timed {
		if g.d8(t+targetTimer) != 0 {
			return
		}
		g.p8(t+targetTimer, wait)
	}
	group := g.d32(t + targetGroup)
	g.lightFor(g.d32(t+targetLamp), group+groupPoints, group+groupMore)
	g.effectAny(g.d32(t + targetEffect))
	g.showAny(g.d32(group + groupScript))
	g.showAny(g.d32(t + targetScript))
}

// A drop target's record.
const (
	dropLamp  = 0x02
	dropSound = 0x06
	dropDown  = 0x0B
	dropNext  = 0x1E // of its bank
	dropBank  = 0x22

	bankFlags  = 0x04 // bit 0: stays down
	bankPoints = 0x16
	bankScript = 0x16

	redrawTop = 0x2A60 // of the stack of what is to be drawn: 1 and a target
	raiseTop  = 0x2AD0 // and of the banks that come up again
)

func (g *Game) dropTarget(t uint32) {
	v, bank := g.vars(), g.d32(t+dropBank)
	if lamp := g.d32(t + dropLamp); lamp != 0 {
		g.light(lamp)
	}
	g.addPoints(bank + bankPoints)
	if a := g.d32(t + dropSound); a != 0 {
		g.sound(a)
	}
	g.p8(t+dropDown, 0xFF)
	top := g.d32(v+redrawTop) - 6
	g.p32(top+2, t)
	g.p16(top, 1)
	g.p32(v+redrawTop, top)
	for o := g.d32(bank); o != 0; o = g.d32(o + dropNext) {
		if g.d8(o+dropDown) == 0 {
			return
		}
	}
	g.showAny(g.d32(bank + bankScript))
	if g.d8(bank+bankFlags)&1 == 0 {
		top := g.d32(v+raiseTop) - 4
		g.p32(top, bank)
		g.p32(v+raiseTop, top)
	}
}

// throwBall gives the ball a fixed speed while a goal is open.
func (g *Game) throwBall(b ball, t uint32) {
	goal := g.d32(t + 2)
	if g.d8(goal+goalOpen)&g.playerMask() == 0 {
		return
	}
	b.p32(ballSpeedX, g.d32(t+6))
	g.reach(goal)
}

const (
	countdowns = 0x28E6 // a list of records with a timer
	triggers1  = 0x28B6 // the triggers of the table,
	triggers2  = 0x28CE // and of the ramps
)

// countDown puts the values back that were raised for a time (2CB69h).
func (g *Game) countDown() {
	const (
		frames = 0x26
		first  = 0x28 // 8 bytes
		now    = 0x30 // and what was added to them
	)
	for p := g.d32(g.vars() + countdowns); g.d32(p) != 0; p += 4 {
		r := g.d32(p)
		left := g.d16(r + frames)
		if left == 0 {
			continue
		}
		g.p16(r+frames, left-1)
		if left > 1 {
			continue
		}
		g.p32(r+now, g.d32(r+first))
		g.p32(r+now+4, g.d32(r+first+4))
		g.p32(r+now+8, 0)
		g.p32(r+now+12, 0)
		break // the others wait a frame, as in the original
	}
}

// waitTimers counts the frames until bumpers, slingshots and targets can be
// hit again (2CBCFh).
func (g *Game) waitTimers() {
	v := g.vars()
	tick := func(a uint32) {
		if n := g.d8(a); n != 0 {
			g.p8(a, n-1)
		}
	}
	for _, list := range [...]uint32{bumperList, slingList} {
		at := g.d32(v + list)
		for p := at; g.d16(p) != 0; p += 2 {
			tick(index(at, int(g.s16(p)), 1) + hitTimer)
		}
	}
	for _, list := range [...]uint32{triggers1, triggers2} {
		for p := g.d32(v + list); g.d32(p) != 0; p += 4 {
			if t := g.d32(p); g.d16(t) == triggerTarget {
				tick(t + targetTimer)
			}
		}
	}
}
