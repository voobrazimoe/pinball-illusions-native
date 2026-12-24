package port

const (
	sines   = 0x16981 // of a full turn in 800h steps, times 8000h
	cosines = 0x16D81

	topSpeed = 0xFFF

	bumperList = 0x28D6 // the lamps and scores of the bumpers,
	slingList  = 0x28DA // and of the slingshots
)

// The four words of a surface.
const (
	glance   = ballMaterial + 2*iota // a flatter hit than this only slides
	spring                           // what is left of the speed, of 100h
	deadStop                         // a softer hit stops
	grip                             // how slowly the spin follows, of 100h
)

func (g *Game) sin(angle int16) int32 { return int32(g.s16(index(sines, int(angle), 2))) }
func (g *Game) cos(angle int16) int32 { return int32(g.s16(index(cosines, int(angle), 2))) }

// bounce sends a ball away from what it touches (12C20h).
func (g *Game) bounce(b ball) {
	v := g.vars()
	limit := func(speed int16) int16 { return min(max(speed, -topSpeed), topSpeed) }
	x, y := int32(limit(b.s16(ballSpeedX)+g.s16(v+pushX))), int32(limit(b.s16(ballSpeedY)+g.s16(v+pushY)))

	// the speed into the surface and along it
	back := (0x800 - b.s16(ballAngle)) & 0x7FF
	sin, cos := g.sin(back), g.cos(back)
	in, along := int16((x*cos-y*sin)<<3>>16), int16((x*sin+y*cos)<<3>>16)
	if push := b.s16(ballFlipY); push != 0 {
		if uint16(abs(push-in)) <= 4000 {
			along += b.s16(ballFlipX)
		}
		in += push
	}
	b.p32(ballFlipX, 0)
	if in > 0 {
		in, along = g.reflect(b, in, along)
	}

	sin, cos = g.sin(b.s16(ballAngle)), g.cos(b.s16(ballAngle))
	x, y = int32(in)*cos-int32(along)*sin, int32(in)*sin+int32(along)*cos
	b.p16(ballSpeedX, limit(int16(x>>15)-g.s16(v+pushX)))
	b.p16(ballSpeedY, limit(int16(y>>15)-g.s16(v+pushY)))
	if b.s16(ballTouching) >= 6 { // too deep in it
		const out = -0x200
		b.p32(ballExactX, b.d32(ballExactX)+uint32(out*cos>>14))
		b.p32(ballExactY, b.d32(ballExactY)+uint32(out*sin>>14))
	}
}

// reflect turns the speed of a ball that hits a surface, and spins it.
func (g *Game) reflect(b ball, in, along int16) (int16, int16) {
	in = -in
	wide := int32(along) << 4
	switch {
	case in>>1+1 >= -abs(int16(wide>>16)), // nearly along the surface
		abs(int16(wide/int32(in))) >= b.s16(glance),
		in >= b.s16(deadStop):
		in = 0
	default:
		if n := b.d8(ballBumper); n != 0 && in <= -50 {
			in -= 5500
			g.hitBumper(n)
		} else if n := b.d8(ballSling); n != 0 && in <= -100 {
			in -= 3500
			along += b.s16(ballKick)
			g.hitSling(n)
		}
		in = int16(int32(in) * int32(b.s16(spring)) >> 8)
	}

	spin := int16(int32(b.s16(ballSpin)-along) << 8 / int32(b.s16(grip)))
	along += spin * 5 >> 3
	b.p16(ballSpin, b.s16(ballSpin)-spin)
	switch drag := int16(uint16(abs(along))>>12 + 1); {
	case along > 0:
		along -= drag
	case along < 0:
		along += drag
	}
	return in, along
}

// A bumper's or slingshot's record.
const (
	hitNow   = 0x00
	hitTimer = 0x01
	hitSound = 0x02 // address of the effect
	hitScore = 0x06
	hitLamp  = 0x16

	hitFrames = 6 // until it can score again
)

// hitRecord finds record n, from 1, of a list, and tells whether it is ready.
func (g *Game) hitRecord(list uint32, n uint8) (rec uint32, ready bool) {
	at := g.d32(g.vars() + list)
	rec = index(at, int(g.s16(at+2*uint32(n)-2)), 1)
	return rec, g.d8(rec+hitTimer) == 0
}

// hitLight lights the lamp of a record.
func (g *Game) hitLight(rec uint32) {
	g.p8(rec+hitTimer, hitFrames)
	g.p32(regA3, rec+hitLamp)
	g.keep(func() { g.original(0x2FD11) })
}

func (g *Game) hitBumper(n uint8) {
	rec, ready := g.hitRecord(bumperList, n)
	if !ready {
		return
	}
	g.hitLight(rec)
	if score := g.d32(rec + hitScore); score != 0 {
		g.p32(regA0, score)
		g.keep(func() { g.original(0x2FE8E) })
	}
	if a := g.d32(rec + hitSound); a != 0 {
		g.keep(func() { g.sound(a) })
	}
}

func (g *Game) hitSling(n uint8) {
	rec, ready := g.hitRecord(slingList, n)
	g.p8(rec+hitNow, 0xFF)
	if !ready {
		return
	}
	g.hitLight(rec)
	if a := g.d32(rec + hitSound); a != 0 {
		g.keep(func() { g.sound(a) })
	}
}

// keep leaves the ball where the original expects it, whatever f does.
func (g *Game) keep(f func()) {
	b := g.d32(regBall)
	f()
	g.p32(regBall, b)
}
