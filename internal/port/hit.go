package port

// Tables of how two balls hit each other.
const (
	pairs     = 0x24C19 // by their distance: 4 words each
	pairRows  = 0x13760 // where the rows of pairs are
	pairKinds = 0x13784 // where the original's code for each direction is

	// For each distance across the direction, what a speed of -100h to FFh
	// turns into: its parts sin*cos, cos*cos and sin*sin.
	mixed     = 0x17F81
	straight  = 0x1B381
	across    = 0x1E781
	turnedRow = 0x14493 // where a distance is in them
)

// hit lets two balls that touch exchange speed, and moves them apart.
func (g *Game) hit(b, o ball) {
	const (
		reach = 17
		touch = 16
	)
	if !b.moves() || b.d8(ballLayer) != o.d8(ballLayer) {
		return
	}
	dx, dy := o.s16(ballX)-b.s16(ballX), o.s16(ballY)-b.s16(ballY)
	if dx > reach || dx < -reach || dy > reach || dy < -reach {
		return
	}
	p := index(index(pairs, int(g.s16(index(pairRows, int(dy), 2))), 1), int(dx), 8)
	dist := g.d16(p)
	if dist == 0 {
		return
	}
	if dist < touch {
		x, y := uint32(int32(g.s16(p+4))), uint32(int32(g.s16(p+6)))
		if dy < 0 {
			o.p32(ballExactX, o.d32(ballExactX)+x)
			o.p32(ballExactY, o.d32(ballExactY)+y)
		} else {
			b.p32(ballExactX, b.d32(ballExactX)-x)
			b.p32(ballExactY, b.d32(ballExactY)-y)
		}
	}

	bx, by := b.s16(ballSpeedX)>>4, b.s16(ballSpeedY)>>4
	ox, oy := o.s16(ballSpeedX)>>4, o.s16(ballSpeedY)>>4
	var turned int16 // the smaller part of the distance
	var apart, steep, falling bool
	switch kind := pairKinds + uint32(int32(g.s16(index(pairKinds, int(g.s16(p+2)), 2)))); kind {
	case 0x13794:
		turned, apart = -dy, ox < bx
	case 0x138FC:
		turned, apart, steep = -dx, oy <= by, true
	case 0x13A5E:
		turned, apart, falling = dy, ox < bx, true
	case 0x13BB3:
		turned, apart, steep, falling = -dx, oy > by, true, true
	case 0x13D2B:
		turned, apart, steep, falling = dx, oy <= by, true, true
	case 0x13E9A:
		turned, apart, falling = -dy, ox > bx, true
	case 0x14004:
		turned, apart, steep = dx, oy > by, true
	case 0x1415D:
		turned, apart = dy, ox > bx
	default:
		panic("port: no such direction between balls")
	}
	if apart {
		return
	}
	row := uint32(g.d16(index(turnedRow, int(turned), 2)))
	at := func(table uint32, speed int16) int16 { return g.s16(index(table+row, int(speed), 2)) }
	// given is the part of a speed that goes over to the other ball.
	given := func(x, y int16) (int16, int16) {
		xx, yy, xy, yx := at(straight, x), at(across, y), at(mixed, y), at(mixed, x)
		if steep {
			xx, yy = at(across, x), at(straight, y)
		}
		switch {
		case falling:
			return xx - xy, yy - yx
		case steep:
			return xy - xx, yx + yy
		}
		return xx + xy, yx - yy
	}
	// the original only knows the sizes of the parts for sure
	less := func(speed, part int16) int16 {
		if (speed < 0) == (part < 0) {
			return speed - part
		}
		return speed + part
	}
	bgx, bgy := given(bx, by)
	ogx, ogy := given(ox, oy)
	bx, by = less(b.s16(ballSpeedX), bgx), less(b.s16(ballSpeedY), bgy)
	ox, oy = less(o.s16(ballSpeedX), ogx), less(o.s16(ballSpeedY), ogy)
	b.p16(ballSpeedX, bx+ogx)
	b.p16(ballSpeedY, by+ogy)
	o.p16(ballSpeedX, ox+bgx)
	o.p16(ballSpeedY, oy+bgy)
}
