package port

// Lists that the variables point to.
const (
	flippers = 0x28FE
	catches  = 0x2902 // places where a flipper stops
	tilted   = 0x2A75
)

// A flipper's record.
const (
	flipperStates = 0x1F7 // its size

	flipperKind   = 0x01 // which way it turns and its place
	flipperX      = 0x02 // the axis
	flipperY      = 0x04
	flipperAngle  = 0x06 // at rest, 78h is a full turn
	flipperRight  = 0x0A // 0 for the right button
	flipperReturn = 0x0C // speed gained in a step when it falls back,
	flipperFall   = 0x0E // the highest,
	flipperSpeed  = 0x10 // now,
	flipperTurn   = 0x12 // where it is, times 40h,
	flipperEnd    = 0x14 // how far it goes,
	flipperGain   = 0x16 // gained in a step when it is pressed,
	flipperFast   = 0x18 // and the highest then
	flipperNow    = 0x1A // where it is
	flipperShape  = 0x1C // the layer it is on
	flipperImage  = 0x28
	flipperImages = 0xB0
	flipperBox    = 0xF2 // for each place, four words
	flipperNear   = 0x1F6
)

// Tables of the program.
const (
	outline0     = 0x10594 // the first row of the ball's outline, by its five pixels
	outline16    = 0x10674 // and the last
	outlineMask  = 0x12BDC // 17 rows
	outlineAt    = 0x168C9 // where its 44 points are
	flipperReach = 0x14E4E // what to add to a position for a flipper at an angle
	flipperDist  = 0x21981
	materials    = 0xC33E
	soundLayer   = 0x100B4
	flipperTurns = 0x11CBC // for each kind, which eighths of a turn it pushes
	nextKind     = 0xDB    // from one kind to the next

	outlineRows = 17
	outlineSize = 0x2C
)

// point is a pixel of the ball's outline: its place in the row's mask, its
// angle and its number around the outline.
type point struct {
	row   int
	mask  uint32
	angle uint16
	no    uint8
}

// outline is all of it but the first and last row, in the order in which the
// original looks: the last that touches counts as the point.
var outline = [...]point{
	{1, 1 << 4, 0x6A9, 0x25}, {1, 1 << 5, 0x684, 0x24}, {1, 1 << 11, 0x57C, 0x1E}, {1, 1 << 12, 0x557, 0x1D},
	{2, 0xFF, 0x6E2, 0x26}, {2, 0xFF00, 0x51E, 0x1C},
	{3, 0xFF, 0x71E, 0x27}, {3, 0xFF00, 0x4E2, 0x1B},
	{4, 0x8000, 0x4A9, 0x1A}, {4, 0xFF, 0x757, 0x28},
	{5, 0x8000, 0x484, 0x19}, {5, 0xFF, 0x77C, 0x29},
	{6, 1, 0x7B0, 0x2A}, {6, 0x1FFFE, 0x450, 0x18},
	{7, 1, 0x7D7, 0x2B}, {7, 0x1FFFE, 0x429, 0x17},
	{8, 1, 0, 0}, {8, 0x1FFFE, 0x400, 0x16},
	{9, 1, 0x29, 1}, {9, 0x1FFFE, 0x3D7, 0x15},
	{10, 1, 0x50, 2}, {10, 0x1FFFE, 0x3B0, 0x14},
	{11, 0x8000, 0x37C, 0x13}, {11, 0xFF, 0x84, 3},
	{12, 0x8000, 0x357, 0x12}, {12, 0xFF, 0xA9, 4},
	{13, 0xFF, 0xE2, 5}, {13, 0xFF00, 0x31E, 0x11},
	{14, 0xFF, 0x11E, 6}, {14, 0xFF00, 0x2E2, 0x10},
	{15, 1 << 4, 0x157, 7}, {15, 1 << 5, 0x17C, 8}, {15, 1 << 11, 0x284, 0xE}, {15, 1 << 12, 0x2A9, 0xF},
}

// touch looks for what a ball touches, and where; it tells whether it is
// anything (10540h). The angle is the mean of all points of the ball's outline
// that lie on something.
func (g *Game) touch(b ball) bool {
	b.p16(ballSurface, 0)
	b.p8(ballSling, 0)
	b.p8(ballBumper, 0)
	rows, ok := g.pixels(b)
	if !ok {
		return false
	}
	// points by quarter, the last one counted twice where two meet
	var quarter [4]uint16
	var sum uint32
	var sides, no uint8
	add := func(angle uint16) { sum = uint32(uint16(sum) + angle) }
	if i := uint32(uint16(rows[0]) >> 6); rows[0] != 0 {
		add(g.d16(outline0 + 2*i))
		quarter[3] += uint16(g.d8(outline0 + 0x40 + i))
		no = g.d8(outline0 + 0x60 + i)
		quarter[1] += uint16(g.d8(outline0 + 0x80 + i))
		sides |= g.d8(outline0 + 0xA0 + i)
		quarter[0] += uint16(g.d8(outline0 + 0xC0 + i))
	}
	for _, p := range outline {
		if rows[p.row]&p.mask == 0 {
			continue
		}
		add(p.angle)
		no = p.no
		switch {
		case p.angle < 0x200:
			quarter[1]++
			quarter[2]++
			sides |= 1
		case p.angle < 0x400:
			quarter[2]++
			quarter[3]++
			sides |= 2
		case p.angle < 0x600:
			quarter[3]++
			quarter[0]++
			sides |= 4
		default:
			quarter[0]++
			quarter[1]++
			sides |= 8
		}
	}
	if i := uint32(uint16(rows[16]) >> 6); rows[16] != 0 {
		add(g.d16(outline16 + 2*i))
		quarter[1] += uint16(g.d8(outline16 + 0x40 + i))
		no = g.d8(outline16 + 0x60 + i)
		quarter[3] += uint16(g.d8(outline16 + 0x80 + i))
		sides |= g.d8(outline16 + 0xA0 + i)
		quarter[2] += uint16(g.d8(outline16 + 0xC0 + i))
	}
	if sides == 0xB || sides == 9 || sides == 0xD { // on both sides of angle 0
		sum += uint32(quarter[2]) * 0x800
	}
	count := (quarter[0] + quarter[1] + quarter[2] + quarter[3]) / 2
	angle := uint16(sum/uint32(count)) & 0x7FF
	b.p16(ballTouching, int16(count))
	b.p16(ballAngle, int16(angle))

	v := g.vars()
	x := g.s16(outlineAt+4*uint32(no)) + b.s16(ballX) + g.s16(v+shiftX)
	y := g.s16(outlineAt+4*uint32(no)+2) + b.s16(ballY) + g.s16(v+shiftY)
	b.p16(ballPointX, x)
	b.p16(ballPointY, y)
	surface := g.surface(b, x, y)
	b.p16(ballSurface, int16(surface))

	mean := (uint32(angle)*outlineSize*0x20 + 0x8000) >> 16
	x = g.s16(outlineAt+4*mean) + b.s16(ballX)
	y = g.s16(outlineAt+4*mean+2) + b.s16(ballY)
	b.p16(ballTouchX, x)
	b.p16(ballTouchY, y)
	g.stopFlipper(b, x, y, angle)
	b.p32(ballFlipX, 0)
	for i := range uint32(4) {
		b.p16(ballMaterial+2*i, g.s16(materials+8*uint32(surface)+2*i))
	}
	g.land(b, surface, x, y)
	return true
}

// surface is the number of the surface at a point: each line is packed into
// pairs of a length and a number, for four parts of 84 pixels.
func (g *Game) surface(b ball, x, y int16) uint8 {
	if x < 0 || y < 0 || y >= tableHeight {
		return 0
	}
	const width = 84
	lines, part := b.d32(ballSurfaces), min(uint32(x)/width, 3)
	x -= int16(part * width)
	at := lines + 0x12C0 + 2*uint32(g.big16(lines+8*uint32(y)+2*part))
	for g.d8(at) != uint8(x) {
		at += 2
	}
	return g.d8(at + 1)
}

// stopFlipper stops the flipper that has the ball in one of the places of a
// list.
func (g *Game) stopFlipper(b ball, x, y int16, angle uint16) {
	const size = 0x12
	for p := g.d32(g.vars() + catches); g.s16(p) >= 0; p += size {
		if g.d8(p+0xC) == b.d8(ballLayer) && uint16(x) >= g.d16(p) && uint16(y) >= g.d16(p+2) &&
			uint16(x) <= g.d16(p+4) && uint16(y) <= g.d16(p+6) && angle >= g.d16(p+8) && angle <= g.d16(p+0xA) {
			g.p16(g.d32(p+0xE)+flipperSpeed, 0)
			return
		}
	}
}

// land does what touching a surface means for the ball. From 20h on they are
// zones, which the rules look at.
func (g *Game) land(b ball, surface uint8, x, y int16) {
	const (
		bumpers = 0x10
		slings  = 0x16
		zones   = 0x20
		kick    = 400
	)
	quiet := g.d8(g.vars()+tilted) != 0
	switch {
	case surface >= zones:
		b.p16(ballZone, int16(surface-zones))
	case surface >= slings:
		b.p16(ballKick, kick-2*kick*int16(surface&1))
		if !quiet {
			b.p8(ballSling, (surface-slings)/2+1)
		}
	case surface >= bumpers:
		if !quiet {
			b.p8(ballBumper, surface-bumpers+1)
		}
	case surface == 10 || surface == 11:
		g.toLayer(b, surface == 10)
		b.p32(ballSpeedX, 0)
		g.sound(soundLayer)
	case surface >= 1 && surface <= 4:
		g.push(b, g.d32(g.vars()+flippers)+uint32(surface-1)*flipperStates, x, y)
	}
}

// push lets a flipper that moves push the ball: the farther from the axis, the
// faster. It loses speed by it (118DFh).
func (g *Game) push(b ball, f uint32, x, y int16) {
	speed := g.s16(f + flipperSpeed)
	if speed == 0 {
		return
	}
	dx, dy := abs(x-g.s16(f+flipperX)), abs(y-g.s16(f+flipperY))
	dist := g.s16(index(flipperDist, int(dx<<6+dy), 2))
	lost := int16(uint16(dist) >> 1)
	if speed >= 0 {
		speed = max(speed-lost, 0)
	} else if uint32(uint16(speed))+uint32(uint16(lost)) > 0xFFFF {
		speed = 0
	} else {
		speed += lost
	}
	g.p16(f+flipperSpeed, uint16(speed))

	const near = 0x2E
	if dist < near {
		dist += (near - dist) >> 3
	}
	eighth := uint32(uint16(b.s16(ballAngle)) >> 8)
	pushes := g.d8(flipperTurns+nextKind*uint32(g.d8(f+flipperKind))+eighth) != 0
	speed *= 2
	if pushes != (speed >= 0) {
		return
	}
	b.p16(ballFlipY, -abs(speed)*dist)
	b.p16(ballFlipX, -speed*8)
	if speed < 0 {
		b.p16(ballFlipY, speed*dist)
	}
}

func abs(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

// pixels gives, for the 17 rows of the ball's outline, the pixels that lie on
// something solid: a flipper that has the ball in its reach, or else the
// table (1237Ch).
func (g *Game) pixels(b ball) (rows [outlineRows]uint32, any bool) {
	v := g.vars()
	x := max(b.s16(ballX), 0) + g.s16(v+shiftX)
	y := max(b.s16(ballY), 0) + g.s16(v+shiftY)
	if y > tableHeight {
		b.p8(ballGone, 0xFF)
		g.toPlunger(b)
		return rows, false
	}
	at, pitch := b.d32(ballShape), 0x2A
	for f := g.d32(v + flippers); g.d8(f) != 0; f += flipperStates {
		turn := int(g.s16(f + flipperNow))
		box := index(f+flipperBox, turn, 8)
		if turn < 0 {
			box += 0x100
		}
		if x < g.s16(box) || y < g.s16(box+2) || x > g.s16(box+4) || y > g.s16(box+6) {
			continue
		}
		g.p8(f+flipperNear, 0xFF)
		if b.d32(ballShape) != g.d32(f+flipperShape) {
			continue
		}
		angle := int16(turn) + g.s16(f+flipperAngle)
		if angle < 0 {
			angle += 0x78
		}
		if angle >= 0x78 {
			angle -= 0x78
		}
		if turn < 0 {
			turn = -turn - 1
		}
		at, pitch = g.d32(f+flipperImage)+uint32(g.d16(f+flipperImages+2*uint32(turn)))<<4, 0x10
		reach := index(flipperReach, int(uint16(angle)), 4)
		x += int16(g.d8(reach)) - g.s16(f+flipperX) + 0x20
		y += int16(g.d8(reach+1)) - g.s16(f+flipperY) + 0x20
		break
	}
	x -= 7
	at += uint32(uint16(int16(int(y)*pitch) + x>>3))
	for i := range rows {
		line := g.big32(at + uint32(i*pitch))
		rows[i] = line >> (8 - x&7) & g.d32(outlineMask+4*uint32(i))
		any = any || rows[i] != 0
	}
	return rows, any
}
