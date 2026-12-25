package port

// Variables of the balls, from vars.
const (
	ballCount  = 0xD32
	ballsLeft  = 0xD34 // of the loop over them
	pushX      = 0xD42 // what a nudge adds to a ball's speed against the table
	pushY      = 0xD44
	shiftX     = 0xD4A // of the table by a nudge, in pixels
	shiftY     = 0xD4C
	othersLeft = 0xD40 // of the loop over the balls after one
	ballList   = 0x1046

	gravityY = 0xE3A // added to the floor's own slope
	gravityX = 0xE40
	cellRows = 0x21E6 // the first cell of each row of 8 lines
	slopes   = 0x28EE
	frozen   = 0xFC5 // the debugging key stops the balls

	refresh = 0xCB8E // frames per second
)

const (
	tableHeight = 600
	ballWidth   = 16
)

// ball is a ball's record.
type ball struct {
	g *Game
	a uint32
}

const (
	ballStuck    = 0x01 // negative: held somewhere
	ballOnFloor  = 0x03 // not 0: does not roll
	ballBumper   = 0x04 // the number of the bumper it touches,
	ballSling    = 0x05 // or of the slingshot,
	ballKick     = 0x06 // and what that adds along its side
	ballLayer    = 0x08 // 0 the table, FFh the ramps
	ballGone     = 0x09
	ballTouching = 0x0C // points in touch
	ballSpeedX   = 0x0E
	ballSpeedY   = 0x10
	ballX        = 0x12 // in pixels
	ballY        = 0x14
	ballFlipX    = 0x1A // speed that a flipper gives
	ballFlipY    = 0x1C
	ballExactX   = 0x1E // in 1/1024 pixels
	ballExactY   = 0x22
	ballSpin     = 0x26
	ballAngle    = 0x28 // of what it touches, 800h is a full turn
	ballTouchX   = 0x2A
	ballTouchY   = 0x2C
	ballPointX   = 0x2E
	ballPointY   = 0x30
	ballSurface  = 0x32
	ballMaterial = 0x34 // four words of the surface
	ballSlopeX   = 0x3C
	ballSlopeY   = 0x3E
	ballSurfaces = 0x50 // of its layer: surfaces,
	ballShape    = 0x54 // solid pixels,
	ballCells    = 0x5C // slope of each cell
	ballZone     = 0x6C
)

func (b ball) d8(f uint32) uint8      { return b.g.d8(b.a + f) }
func (b ball) s16(f uint32) int16     { return b.g.s16(b.a + f) }
func (b ball) d32(f uint32) uint32    { return b.g.d32(b.a + f) }
func (b ball) p8(f uint32, v uint8)   { b.g.p8(b.a+f, v) }
func (b ball) p16(f uint32, v int16)  { b.g.p16(b.a+f, uint16(v)) }
func (b ball) p32(f uint32, v uint32) { b.g.p32(b.a+f, v) }

func (b ball) moves() bool { return b.d8(ballGone) == 0 && int8(b.d8(ballStuck)) >= 0 }

// balls calls f for every ball that moves, with its place in the list.
func (g *Game) balls(f func(i int, b ball)) {
	v := g.vars()
	n := g.d16(v + ballCount)
	for i := range int(n) {
		if b := (ball{g, g.d32(index(v+ballList, i, 4))}); b.moves() {
			f(i, b)
		}
	}
	g.p16(v+ballsLeft, 0)
}

// moveBalls moves the balls and flippers for a frame, in four parts (1023Eh).
func (g *Game) moveBalls() {
	v := g.vars()
	for part := range 4 {
		g.balls(func(_ int, b ball) {
			b.p8(ballOnFloor, 0)
			if part == 0 {
				b.p16(ballZone, -1)
			}
			if g.touch(b) {
				g.bounce(b)
			}
		})
		g.controls()
		if g.d16(v+ballCount) == 0 {
			continue
		}
		g.step()
		g.step()
		if part == 0 && g.d8(v+frozen) != 0 {
			break
		}
	}
	g.flipperSounds()
}

// step moves the balls by their speed, then lets them hit each other
// (133BFh).
func (g *Game) step() {
	v := g.vars()
	g.balls(func(i int, b ball) {
		x, y := b.d32(ballExactX), b.d32(ballExactY)
		x += uint32(int32(g.perFrame(b.s16(ballSpeedX)) >> 1))
		y += uint32(int32(g.perFrame(b.s16(ballSpeedY)) >> 1))
		b.p32(ballExactX, x)
		b.p32(ballExactY, y)
		px, py := int16(int32(x)>>10), int16(int32(y)>>10)
		b.p16(ballX, px)
		b.p16(ballY, py)
		if px >= 4*tableRow || px < -ballWidth || py < -ballWidth {
			g.bringBack(b)
			return
		}

		row := g.s16(index(v+cellRows, int((py+8)>>3), 2))
		cell := row + (px+8)>>3
		kind := g.d8(index(b.d32(ballCells), int(cell), 1))
		slope := index(g.d32(v+slopes), int(kind), 4)
		sx, sy := g.s16(slope)+g.s16(v+gravityX), g.s16(slope+2)+g.s16(v+gravityY)
		b.p16(ballSlopeX, sx)
		b.p16(ballSlopeY, sy)
		if b.d8(ballOnFloor) == 0 {
			b.p16(ballSpeedX, b.s16(ballSpeedX)+sx)
			b.p16(ballSpeedY, b.s16(ballSpeedY)+sy)
		}
		switch spin := b.s16(ballSpin); {
		case spin > 0:
			b.p16(ballSpin, spin-1)
		case spin < 0:
			b.p16(ballSpin, spin+1)
		}

		n := int(g.d16(v + ballCount))
		for j := i + 1; j < n; j++ {
			g.hit(b, ball{g, g.d32(index(v+ballList, j, 4))})
		}
		g.p16(v+othersLeft, 0)
	})
}

// bringBack has a ball launched again that is outside of the table. In a
// multiball one can be knocked off a ramp and fly over the side. The original
// takes what comes after the table's data for its surfaces then.
func (g *Game) bringBack(b ball) {
	g.toPlunger(b)
	if s := g.d16(g.vars() + gameState); s == stateServe || s == stateAgain {
		return // these do not look for lost balls
	}
	b.p8(ballGone, 0xFF)
	if t := g.vars() + saveTime; g.d16(t) == 0 {
		g.p16(t, 2) // as a ball that is lost too early
	}
}

// perFrame turns a speed for 50 frames a second into one for the screen's.
func (g *Game) perFrame(speed int16) int16 {
	return int16(int64(speed) * 50 / int64(g.d16(refresh)))
}

// toPlunger puts a ball back to where it waits for its launch (29A5Ah).
func (g *Game) toPlunger(b ball) {
	x, y := b.s16(ballX)&7+0x11C, b.s16(ballY)&7+0x1FE
	b.p16(ballX, x)
	b.p16(ballY, y)
	b.p32(ballExactX, uint32(x)<<10)
	// the original leaves bits of x above y, where they do no harm
	b.p32(ballExactY, (uint32(x)<<10&^0xFFFF|uint32(y))<<10)
	b.p32(ballSpeedX, b.d32(ballSpeedX)&0xFF00FF+0x2000200)
	b.p8(ballStuck, 0)
	g.toLayer(b, true)
}

// toLayer moves a ball onto the ramps or down to the table (2C467h, 2C414h):
// each layer has its own shape, surfaces, slopes and triggers.
func (g *Game) toLayer(b ball, ramps bool) {
	from, layer := g.vars()+0x28A6, uint8(0)
	if ramps {
		from, layer = from+0x18, 0xFF
	}
	for i := range uint32(6) {
		b.p32(ballSurfaces+4*i, g.d32(from+4*i))
	}
	b.p8(ballLayer, layer)
}
