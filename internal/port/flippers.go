package port

// The pictures of the flippers are made when a table is loaded: for every
// place that a flipper goes through, the file has a picture for that angle.
// It is drawn on the table, and what differs from the table there is kept. The
// shapes for the balls are made too: the table's shape around the flipper with
// the flipper's in it.

// More of a flipper's record.
const (
	flipperStop   = 0x08 // the angle at the other end
	flipperSize   = 0x2C // of the shapes
	flipperBounds = 0xF0

	flipperFull = 120 // a full turn

	flipperData = 0x1502E // selector of the file
	fileRow     = 8       // bytes of a row in one of its four bit planes
	fileWidth   = 8 * fileRow

	pictureColumns = 16 // for each plane
	spareRows      = 2

	shapeRow  = 16 // bytes
	shapeEdge = 32 // rows above and below the flipper, and pixels beside it
)

// outline is how far a flipper at an angle is left of its axis and above it,
// and how many rows it has.
func (g *Game) outline(angle uint32) (left, above, rows uint16) {
	a := flipperReach + 4*angle
	return uint16(g.d8(a)), uint16(g.d8(a + 1)), uint16(g.d8(a + 2))
}

// angles lists those of a flipper, from its rest to the other end.
func (g *Game) angles(f uint32) []uint32 {
	angle, stop := uint32(g.d16(f+flipperAngle)), uint32(g.d16(f+flipperStop))
	step := uint32(1)
	if g.d16(f+flipperRight) != 0 {
		step = flipperFull - 1
	}
	list := []uint32{angle}
	for angle != stop {
		angle = (angle + step) % flipperFull
		list = append(list, angle)
	}
	return list
}

func (g *Game) eachFlipper(do func(f uint32) bool) bool {
	f := g.d32(g.vars() + flippersOf)
	for range 4 {
		if g.d8(f) != flipperNone && !do(f) {
			return false
		}
		f += flipperStates
	}
	return true
}

// loadFlippers makes the pictures and shapes of them all (15030h).
func (g *Game) loadFlippers() bool {
	const name = 0x1503A
	if _, ok := g.load(name, flipperData); !ok {
		return false
	}
	g.keepSelector(g.d16(flipperData))
	return g.eachFlipper(g.boundFlipper) && g.eachFlipper(g.makeFlipper)
}

// boundFlipper notes the box around each place, for the balls, and gets the
// memory (150B0h).
func (g *Game) boundFlipper(f uint32) bool {
	const (
		near      = 16 // pixels
		moreRows  = 50
		noteBytes = 8
	)
	box, next := f+flipperBox, uint32(noteBytes)
	if g.d16(f+flipperRight) != 0 { // from the end of the list
		box, next = f+0x1EA, ^uint32(noteBytes-1)
	}
	total := uint32(moreRows)
	for _, angle := range g.angles(f) {
		left, above, rows := g.outline(angle)
		x, y := g.d16(f+flipperX)-left, g.d16(f+flipperY)-above
		g.p16(box, x-near)
		g.p16(box+2, y-near)
		g.p16(box+4, g.d16(f+flipperBounds))
		g.p16(box+6, y+rows)
		box += next
		total += uint32(rows)
	}
	if !g.allocate(f+flipperFile, total*4*pictureColumns) {
		return false
	}
	g.keepSelector(g.d16(f + flipperFile))
	const shapes = 0x15279 // selector, needed only here
	size := total * 4 * shapeRow
	g.p32(f+flipperSize, size)
	if !g.allocate(shapes, size) {
		return false
	}
	g.keepSelector(g.d16(shapes))
	g.p32(f+flipperImage, g.offset(g.d16(shapes)))
	return true
}

// makeFlipper makes the pictures for all places of one (1527Fh).
func (g *Game) makeFlipper(f uint32) bool {
	picture, shape := uint32(0), uint32(g.d16(f+flipperImages))*shapeRow
	for i, angle := range g.angles(f) {
		g.p16(f+flipperPicture+2*uint32(i), uint16(picture))
		dots := g.flipperDots(angle)
		picture += g.makePicture(f, angle, picture, dots)
		shape += g.makeShape(f, angle, shape, dots)
		g.p16(f+flipperImages+2+2*uint32(i), uint16(shape/shapeRow))
	}
	return true
}

// flipperDots gives the colours of a flipper at an angle, 0 for none, by rows.
func (g *Game) flipperDots(angle uint32) [][fileWidth]uint8 {
	at := g.layer(flipperData)
	for a := range angle {
		_, _, rows := g.outline(a)
		at += uint32(rows+spareRows) * 4 * fileRow
	}
	_, _, rows := g.outline(angle)
	dots := make([][fileWidth]uint8, rows+1)
	for y := range dots {
		for x := range uint32(fileWidth) {
			for bit := range uint32(4) {
				dots[y][x] |= g.c.Mem[at+bit*fileRow+x/8] << (x & 7) >> 7 << bit
			}
		}
		at += 4 * fileRow
	}
	return dots
}

// makePicture writes the picture for one place at offset at of the flipper's
// file, in the form that flipper draws, and returns its size (153B7h, 1549Eh).
func (g *Game) makePicture(f, angle, at uint32, dots [][fileWidth]uint8) uint32 {
	left, above, rows := g.outline(angle)
	x, y := uint32(g.d16(f+flipperX)-left), uint32(g.d16(f+flipperY)-above)
	table := g.c.Mem[g.layer(pictureSelector):]
	to := g.c.Mem[g.layer(f+flipperFile)+at:]
	size := uint32(rows+spareRows) * pictureColumns
	for plane := range uint32(4) {
		for row := range uint32(rows + spareRows) {
			for column := range uint32(pictureColumns) {
				colour := uint8(0)
				if dot := x&^3 + 4*column + plane - x; dot < fileWidth && row < uint32(len(dots)) {
					colour = dots[row][dot]
				}
				if colour == table[plane*planeSize+(y+row)*tableRow+x/4+column] {
					colour = 0
				}
				if colour != 0 && to[column] == 0 {
					to[column] = uint8(row)
				}
				if row > 0 || colour != 0 {
					to[row*pictureColumns+column] = colour
				}
			}
		}
		to = to[size:]
	}
	return 4 * size
}

// makeShape writes the shape for one place, one bit for each pixel, and
// returns its size (16494h).
func (g *Game) makeShape(f, angle, at uint32, dots [][fileWidth]uint8) uint32 {
	left, above, _ := g.outline(angle)
	x, y := g.d16(f+flipperX)-left-shapeEdge, g.d16(f+flipperY)-above-shapeEdge
	from := g.d32(f+flipperShape) + uint32(y*maskRow+uint16(int16(x)>>3))
	to := g.d32(f+flipperImage) + at
	rows := uint32(len(dots) + 2*shapeEdge)
	for row := range rows {
		for i := range uint32(shapeRow) {
			bits := g.big16(from + row*maskRow + i)
			g.p8(to+row*shapeRow+i, uint8(bits<<(x&7)>>8))
		}
		if row < shapeEdge || row >= rows-shapeEdge {
			continue
		}
		for i, colour := range dots[row-shapeEdge] {
			if colour != 0 {
				i += shapeEdge
				a := to + row*shapeRow + uint32(i/8)
				g.p8(a, g.d8(a)|0x80>>(i&7))
			}
		}
	}
	return rows * shapeRow
}
