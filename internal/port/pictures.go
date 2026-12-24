package port

// Lamps and targets are drawn into the copy of the table's picture, and on the
// screen where no ball covers them.
const (
	lampFile   = 0x28C19 // selectors of files with pictures: first their
	targetFile = 0x28C25 // offsets, then for each its width, height and pixels
	shapeFile  = 0x28C2B // of drop targets, for the balls

	pictureWidth  = 0x28C39 // of the last picture
	pictureHeight = 0x28C3D

	lampWanted   = 0x283BE // FFh or 0 for each lamp,
	lampDrawn    = 0x284BD // and what is on the screen
	targetWanted = 0x285BC // 100 records of 8: what is on the screen,
	targetCount  = 100     // what it should be, and the place
	dropWanted   = 0x288DC // 100 records of 8: what it should be, what is on
	//                        the screen, and the target's record
)

// drawLamps draws the lamps that changed (29033h). The file has the pictures
// of the dark ones after the others. A lamp that goes dark makes the original
// skip as many lamps, so that mostly one of them goes dark in a frame.
func (g *Game) drawLamps() {
	count := g.c.R32(g.layer(lampFile))
	for i := uint32(0); i < count; i++ {
		wanted := g.d8(lampWanted + i)
		if wanted == g.d8(lampDrawn+i) {
			continue
		}
		g.p8(lampDrawn+i, wanted)
		if wanted == 0 {
			i += count / 2
		}
		g.lampPicture(i)
	}
}

// lampPicture draws one of the lamps' pictures, whose place is in the file
// too, all in bytes of a plane (2909Fh). A 0 is no pixel.
func (g *Game) lampPicture(no uint32) {
	mem, file := g.c.Mem, g.layer(lampFile)
	from := file + g.c.R32(file+4*no)
	x, y, width, height := g.c.R32(from), g.c.R32(from+4), g.c.R32(from+8), g.c.R32(from+12)
	from += 16
	g.p32(pictureWidth, width)
	g.p32(pictureHeight, height)
	picture, cover := g.layer(pictureSelector), g.layer(coverSelector)
	for plane := range uint32(4) {
		g.screen(plane)
		for row := range height {
			at := plane*planeSize + (y+row)*tableRow + x
			for i := range width {
				if colour := mem[from]; colour != 0 {
					mem[picture+at+i] = colour
					if mem[cover+at+i] == 0 {
						g.put(tableStart+at-plane*planeSize+i, colour)
					}
				}
				from++
			}
		}
	}
}

// drawPicture draws a target's, whose place counts pixels (29265h). FFh is no
// pixel.
func (g *Game) drawPicture(no, x, y uint32) {
	mem, file := g.c.Mem, g.layer(targetFile)
	from := file + g.c.R32(file+4*no)
	width, height := g.c.R32(from), g.c.R32(from+4)
	from += 8
	g.p32(pictureWidth, width)
	g.p32(pictureHeight, height)
	picture, cover := g.layer(pictureSelector), g.layer(coverSelector)
	for column := range uint32(4) {
		plane := (x + column) & 3
		g.screen(plane)
		for row := range height {
			at := (y+row)*tableRow + x/4 + (x&3+column)/4
			for i := range width / 4 {
				if colour := mem[from]; colour != 0xFF {
					mem[picture+plane*planeSize+at+i] = colour
					// the original takes the plane for the column here
					if mem[cover+column*planeSize+at+i] == 0 {
						g.put(tableStart+at+i, colour)
					}
				}
				from++
			}
		}
	}
}

// A picture that lights up: its place and number.
const (
	lightX  = 0x00
	lightY  = 0x04
	lightNo = 0x08
)

// setTarget has one drawn, lit or not (28E7Bh).
func (g *Game) setTarget(a uint32, lit uint8) {
	t := targetWanted + 8*g.d32(a+lightNo)
	g.p8(t+1, lit)
	g.p16(t+2, uint16(g.d32(a+lightX)))
	g.p16(t+4, uint16(g.d32(a+lightY)))
}

// drawTargets draws those that changed (28F41h).
func (g *Game) drawTargets() {
	for i := range uint32(targetCount) {
		t := targetWanted + 8*i
		lit := g.d8(t + 1)
		if g.d8(t) == lit {
			continue
		}
		g.p8(t, lit)
		no := 2 * i
		if lit != 0 {
			no--
		}
		g.drawPicture(no, uint32(g.d16(t+2)), uint32(g.d16(t+4)))
	}
}

// More of a drop target's record.
const (
	dropShift      = 0x26 // of its shape: the offset in the layer,
	dropTable      = 0x2A // 1 on the table, else on the ramps,
	dropX          = 0x2E
	dropY          = 0x32
	dropPicture    = 0x36
	dropShape      = 0x3A // the number of its shape,
	dropBits       = 0x3E // and its place in the first byte
	dropShapeWidth = 0x42
	dropNumber     = 0x44
)

// setDrop has a drop target put down or up (28E5Dh).
func (g *Game) setDrop(t uint32, down uint8) {
	a := dropWanted + 8*uint32(g.d16(t+dropNumber))
	g.p8(a, down)
	g.p32(a+2, t)
}

// drawDropTargets draws those that changed, and puts them in the balls' way or
// out of it (28EA6h).
func (g *Game) drawDropTargets() {
	for i := range uint32(targetCount) {
		a := dropWanted + 8*i
		down := g.d8(a)
		if down == g.d8(a+1) {
			continue
		}
		g.p8(a+1, down)
		t := g.d32(a + 2)
		if n := g.d32(t + dropPicture); n != 0 {
			g.drawPicture(2*n-uint32(down&1), g.d32(t+dropX), g.d32(t+dropY))
		}
		if w := g.d16(t + dropShapeWidth); w != 0 {
			g.p32(pictureWidth, uint32(w))
		}
		g.shapeDrop(t, down != 0)
	}
}

// shapeDrop takes the target's solid pixels out of its layer or puts them back
// (2942Ch).
func (g *Game) shapeDrop(t uint32, down bool) {
	const tableShape, rampShape = 0x28AA, 0x28C2 // from vars
	bytes := g.d32(pictureWidth) / 8
	switch bytes {
	case 2, 3, 4, 6:
	default:
		return
	}
	shape := uint32(rampShape)
	if g.d32(t+dropTable) == 1 {
		shape = tableShape
	}
	to := g.d32(g.vars()+shape) + g.d32(t+dropShift)
	file := g.layer(shapeFile)
	from := file + g.c.R32(file+4*g.d32(t+dropShape))
	shift := g.d32(t + dropBits)
	for range g.d32(pictureHeight) {
		for i := range bytes {
			bits := uint16(g.c.Mem[from]) << 8 >> shift
			from++
			for k, b := range [2]uint8{uint8(bits >> 8), uint8(bits)} {
				at := to + i + uint32(k)
				if down {
					g.p8(at, g.d8(at)&^b)
				} else {
					g.p8(at, g.d8(at)|b)
				}
			}
		}
		to += maskRow
	}
}
