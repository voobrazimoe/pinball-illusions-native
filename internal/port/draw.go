package port

import "slices"

// A table is 336 by 600 pixels. The video memory has it below the display, in
// four planes with every fourth pixel each. Two copies in memory have the same
// form, but one plane after the other: the picture without the balls and
// flippers, and what the balls cover.
const (
	tableRow   = 336 / 4 // bytes of a row in a plane
	planeSize  = tableRow * tableHeight
	tableStart = 0x1500 // in the video memory
	maskRow    = 336 / 8

	videoSelector   = 0xA117
	pictureSelector = 0xA119
	coverSelector   = 0xA11B
)

// screen selects a plane of the video memory for put.
func (g *Game) screen(plane uint32) {
	const sequencer, mapMask = 0x3C4, 2
	g.c.Out(sequencer, mapMask)
	g.c.Out(sequencer+1, 1<<(plane&3))
}

func (g *Game) put(at uint32, colour uint8) { g.c.Video.Write(uint16(at), colour) }

// Variables of the scrolling, from vars.
const (
	seenTop    = 0xD58 // the first row of the table that is seen,
	seenShown  = 0x9A  // and the last one that was shown
	seenMost   = 0xD54 // the largest seenTop
	seenAbove  = 0xD52 // rows that should be seen above the ball
	scrollSlow = 0xE3C
	seenUp     = 0x98  // without a game: the table moves back up
	ballSeen   = 0xD5A // x and y of the ball that is followed

	displayStart = 0xBAD2 // a variable of the program: where the picture begins
)

// scroll follows the lowest ball (301C9h).
func (g *Game) scroll() {
	v := g.vars()
	top := g.d16(v + seenTop)
	step := int16(g.d16(v+ballSeen+2)-top-g.d16(v+seenAbove)) / g.s16(v+scrollSlow)
	if step < 0 {
		if int16(top) <= 32 {
			step >>= 1
		}
		if top += uint16(step); int16(top) < 0 {
			top = 0
		}
	} else if most := g.d16(v + seenMost); most-top <= 0xFFCE {
		top = min(top+uint16(step>>1), most)
	}
	g.scrollTo(top)
}

// scrollShow moves the table down and up while nobody plays (30114h).
func (g *Game) scrollShow() {
	v := g.vars()
	top, most := g.d16(v+seenShown), g.d16(v+seenMost)
	if g.d8(v+seenUp) != 0 {
		if top--; int16(top) < 0 {
			top = 0
			g.p8(v+seenUp, 0)
		}
		top = min(top, most)
	} else if top++; top >= most {
		top = most
		g.p8(v+seenUp, 0xFF)
	}
	g.scrollTo(top)
}

func (g *Game) scrollTo(top uint16) {
	v := g.vars()
	g.p16(v+seenTop, top)
	g.p16(v+seenShown, top)
	g.p16(displayStart, (top+g.d16(v+shiftY))*tableRow+tableStart)
}

// waitFrame waits for the next picture and changes what moves (29889h).
func (g *Game) waitFrame() {
	const (
		frameDone  = 0xBAD1
		callbackNo = 0x2982A
		wait       = 0x298BC // where the host takes over,
		drawn      = 0x298EE // and may show the picture
		musicFrame = 0x298EF
		copyLayers = 0x27D0A // the display
	)
	g.p8(frameDone, 0)
	g.run(musicFrame, copyLayers)
	g.drawLamps()
	g.drawTargets()
	g.p16(callbackNo, 0)
	g.c.Hook(wait)

	v := g.vars()
	if n := int(g.d16(v + ballCount)); n > 0 {
		g.p32(v+ballSeen, 0)
		for i := range n {
			b := ball{g, g.d32(index(v+ballList, i, 4))}
			g.p32(regBall, b.a)
			g.eraseBall(b)
		}
	}
	g.drawDropTargets()
	g.drawBalls()
	g.drawFlippers()
	g.c.Hook(drawn)
}

// Of a ball, to put back what was under it.
const (
	ballMask    = 0x58 // where things of the table are above its layer
	ballPlanes  = 0x6E // the plane of its first column, and planes to write
	ballAt      = 0x70 // in the video memory, or 0
	ballCovered = 0x72 // its first pixel
)

// dot is a pixel of a ball's picture.
type dot struct {
	x, y   uint32
	colour uint8
}

// ballPicture finds the picture of a table's ball. The original has it as code
// that writes each pixel unless the mask is set there:
//
//	test gs:[ebx+n], ah
//	jne over
//	mov byte [esi+at], colour
//
// for every fourth column in turn, the even ones of these before the odd ones.
// All balls have the same round shape.
func (g *Game) ballPicture() []dot {
	const (
		table     = 0xA311  // the number of the table
		pictures  = 0x26957 // the code for each, and that to erase the ball,
		codeBytes = 0xE80   // which follows it
	)
	no := uint32(g.d8(table) - 1)
	if g.ballDots[no] != nil {
		return g.ballDots[no]
	}
	a := g.d32(pictures + 4*no)
	code := g.mem[a : a+codeBytes]
	value := func(modrm uint8, at []byte) (uint32, []byte) { // of 0, 1 or 4 bytes
		switch modrm >> 6 {
		case 0:
			return 0, at
		case 1:
			return uint32(at[0]), at[1:]
		}
		return uint32(at[0]) | uint32(at[1])<<8, at[4:]
	}
	var dots []dot
	half, before := uint32(0), uint32(0)
	for i := 0; i < len(code)-16; i++ {
		if code[i] != 0x65 || code[i+1] != 0x84 {
			continue
		}
		_, rest := value(code[i+2], code[i+3:])
		if rest[0] != 0x75 || rest[2] != 0xC6 {
			continue
		}
		at, rest := value(rest[3], rest[4:])
		if at < before {
			half++
		}
		before = at
		dots = append(dots, dot{at%tableRow*4 + half/2, at / tableRow, rest[0]})
	}
	slices.SortStableFunc(dots, func(a, b dot) int { return int(a.x&3) - int(b.x&3) })
	g.ballDots[no] = dots
	return dots
}

// drawBalls draws them where they are, but not under what is above them, and
// notes the lowest one to follow (14C46h).
func (g *Game) drawBalls() {
	v := g.vars()
	n := int(g.d16(v + ballCount))
	if n == 0 {
		return
	}
	at := func(i int) ball { return ball{g, g.d32(index(v+ballList, i, 4))} }
	g.p32(v+ballSeen, at(0).d32(ballX))
	for i := range n {
		b := at(i)
		x, y := max(b.s16(ballX), 0), max(b.s16(ballY), 0)
		if y < tableHeight && (n == 1 || b.d8(ballNew) == 0) && uint16(y) >= g.d16(v+ballSeen+2) {
			g.p16(v+ballSeen, uint16(x))
			g.p16(v+ballSeen+2, uint16(y))
		}
	}
	for i := range n {
		b := at(i)
		g.p32(regBall, b.a)
		g.drawBall(b)
		g.cover(b, 0x80)
	}
}

// drawBall draws one (2690Eh).
func (g *Game) drawBall(b ball) {
	x, y := uint32(uint16(b.s16(ballX))), uint32(uint16(b.s16(ballY)))
	at := y*tableRow + x/4
	mask := g.c.Base(g.d16(0xA10B)) + b.d32(ballMask) + at/2
	at += tableStart
	first := x & 3
	plane := uint32(4)
	for _, d := range g.ballPicture() {
		bit := x&7 + d.x
		if g.c.Mem[mask+d.y*maskRow+bit/8]&(0x80>>(bit&7)) != 0 {
			continue
		}
		if p := (first + d.x) & 3; p != plane {
			plane = p
			g.screen(p)
		}
		g.put(at+d.y*tableRow+(first+d.x)/4, d.colour)
	}
	b.p16(ballPlanes, int16(first<<8|0x11<<first))
	b.p16(ballAt, int16(at))
}

// eraseBall puts the table's picture back where the ball was (14DD6h).
func (g *Game) eraseBall(b ball) {
	if at := uint32(uint16(b.s16(ballAt))); at != 0 {
		picture := g.layer(pictureSelector) - tableStart
		first := uint32(b.d8(ballPlanes + 1))
		plane := uint32(4)
		for _, d := range g.ballPicture() {
			p, to := (first+d.x)&3, at+d.y*tableRow+(first+d.x)/4
			if p != plane {
				plane = p
				g.screen(p)
			}
			g.put(to, g.c.Mem[picture+p*planeSize+to])
		}
	}
	g.uncover(b)
}

// cover notes that the ball is above what else is drawn (269D7h).
func (g *Game) cover(b ball, value uint8) {
	b.p32(ballCovered, uint32(uint16(b.s16(ballY)))*4*tableRow+uint32(uint16(b.s16(ballX))))
	g.setCover(b, value)
}

func (g *Game) uncover(b ball) { g.setCover(b, 0) } // 269B0h

func (g *Game) setCover(b ball, value uint8) {
	cover, at := g.layer(coverSelector), b.d32(ballCovered)
	for _, d := range g.ballPicture() {
		x := at&3 + d.x
		g.c.Mem[cover+x&3*planeSize+at/4+d.y*tableRow+x/4] = value
	}
}

// More of a flipper's record. Its angles count 3 degrees each.
const (
	flipperNone    = 3      // in the first byte
	flipperPicture = 0x30   // offsets of the pictures, by the turn
	flipperFile    = 0x1F2  // selector
	flipperShown   = 0x1F4  // the turn on the screen
	flippersOf     = 0x28FE // from vars
)

// drawFlippers draws those that moved (156C4h).
func (g *Game) drawFlippers() {
	f := g.d32(g.vars() + flippersOf)
	for range 4 {
		if g.d8(f) != flipperNone {
			turn, shown := g.s16(f+flipperNow), g.s16(f+flipperShown)
			if turn != shown {
				g.flipper(f, shown, true)
				g.p16(f+flipperShown, uint16(turn))
				g.flipper(f, turn, false)
			} else if g.d8(f+flipperNear) != 0 {
				g.p8(f+flipperNear, 0)
				g.flipper(f, turn, false)
			}
		}
		f += flipperStates
	}
}

// flipper draws one, or puts the table's picture back where it was (1572Dh,
// 15C1Ah). A picture has 16 columns for each plane. The top of a column says
// how many rows are free above it, and it ends with a 0.
func (g *Game) flipper(f uint32, turn int16, erase bool) {
	const (
		fullTurn = 120
		columns  = 16
		mostRows = 55
	)
	angle := g.s16(f+flipperAngle) + turn
	if angle >= fullTurn {
		angle -= fullTurn
	}
	if angle < 0 {
		angle += fullTurn
	}
	outline := flipperReach + 4*uint32(angle) // left and above of the axis, and rows
	x := g.d16(f+flipperX) - uint16(g.d8(outline))
	y := uint32(g.d16(f+flipperY)) - uint32(g.d8(outline+1))
	rows := uint32(g.d8(outline+2)) + 2
	at := y*tableRow + uint32(x/4)
	from := g.layer(f+flipperFile) + uint32(g.d16(f+flipperPicture+2*uint32(max(turn, -turn))))
	picture := g.layer(pictureSelector)
	for plane := range uint32(4) {
		g.screen(plane)
		for column := range uint32(columns) {
			top := uint32(g.c.Mem[from+column])
			if top == 0 {
				continue
			}
			for row := top; row < top+mostRows; row++ {
				colour := g.c.Mem[from+row*columns+column]
				if colour == 0 {
					break
				}
				to := at + row*tableRow + column
				if erase {
					colour = g.c.Mem[picture+plane*planeSize+to]
				}
				g.put(tableStart+to, colour)
			}
		}
		from += rows * columns
	}
}

// A ball that is lost gets a place below the table, where erasing it does no
// harm.
const belowTable = 0xDBD8 - 1<<16

// clearBelow clears the rows there (2994Ah).
func (g *Game) clearBelow() {
	const rows = 4
	for plane := range uint32(4) {
		g.screen(plane)
		for i := range uint32(rows * tableRow) {
			g.put(tableStart+planeSize+i, 0)
		}
	}
}

// drawRoutines are those that draw, as the original's code calls them.
func (g *Game) drawRoutines() []Routine {
	theBall := func() ball { return ball{g, g.d32(regBall)} }
	return []Routine{
		{Addr: 0x1048B, Name: "restFlippers", Run: g.restFlippers},
		{Addr: 0x14C46, Name: "drawBalls", Run: g.drawBalls},
		{Addr: 0x14DD6, Name: "eraseBall", Run: func() { g.eraseBall(theBall()) }},
		{Addr: 0x156C4, Name: "drawFlippers", Run: g.drawFlippers},
		{Addr: 0x28E5D, Name: "setDrop", Run: func() { g.setDrop(g.d32(regA0), g.d8(regD0)) }},
		{Addr: 0x28E7B, Name: "setTarget", Run: func() { g.setTarget(g.d32(regA0), g.d8(regD0)) }},
		{Addr: 0x28EA6, Name: "drawDropTargets", Run: g.drawDropTargets},
		{Addr: 0x28F41, Name: "drawTargets", Run: g.drawTargets},
		{Addr: 0x29033, Name: "drawLamps", Run: g.drawLamps},
		{Addr: 0x29889, Name: "waitFrame", Run: g.waitFrame, Waits: true},
		{Addr: 0x2EF7A, Name: "lamps", Run: g.lamps},
		{Addr: 0x30114, Name: "scrollShow", Run: g.scrollShow},
		{Addr: 0x301C9, Name: "scroll", Run: g.scroll},
		{Addr: 0x30784, Name: "targets", Run: g.targets},
	}
}
