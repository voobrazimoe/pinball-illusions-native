package port

// The menu's video mode, its colours and the moving pattern.

const (
	graphicsPort = 0x3CE
	menuSplit    = 0x1BD // the line below the picture
	lastColours  = 9
)

func (g *Game) setMenuMode() {
	g.p8(textScreen, 1)
	g.register(sequencerPort, 1, 0x89)
	g.unlock()
	g.registers(crtcPort, [][2]uint8{{0x01, 0x25}, {0x02, 0x27}, {0x03, 0x8F}, {0x04, 0x2A}, {0x05, 0x90},
		{0x06, 0x0E}, {0x07, 0x3E}, {0x09, 0x41}, {0x10, 0xD7}, {0x11, 0x2C}, {0x12, 0xBF}, {0x13, 0x17},
		{0x14, 0}, {0x15, 0xD6}, {0x16, 0xF8}, {0x17, 0xE3}})
	const lines480 = 0xC0
	g.c.Out(miscPort, g.c.In(miscRead)|lines480)
	for i := uint8(16); i > 0; i-- {
		g.attribute(i-1, i-1)
	}
}

// copyMode has a write copy the four planes of the last byte that was read.
func (g *Game) copyMode() {
	g.register(graphicsPort, 5, 1)
	g.register(sequencerPort, 2, 0x0F)
}

// textMode has a write add dots to what was read.
func (g *Game) textMode() {
	g.register(graphicsPort, 3, 0x10)
	g.register(graphicsPort, 2, 0x0F)
	g.register(graphicsPort, 5, 8)
}

func (g *Game) clearVideo(size uint32) {
	g.register(sequencerPort, 2, 0x0F)
	g.fillVideo(size, 0)
}

func (g *Game) fillVideo(size uint32, b uint8) {
	for a := range size {
		g.put(a, b)
	}
}

// fillLine draws the line below the picture.
func (g *Game) fillLine() {
	g.fillVideo(menuBytes, 0xFF)
}

func (g *Game) startScroll() {
	for _, a := range [...]uint32{menuNext, menuDrawn, menuShown} {
		g.p16(a, menuStart)
	}
	g.p8(figureWait, 3)
}

// startColours begins with the first palette, from white or black (36AEh).
func (g *Game) startColours(white bool) {
	g.p8(coloursNumber, 1)
	g.p16(coloursLeft, 300)
	g.p32(fadeFrom, noColours)
	if white {
		g.p32(fadeFrom, oneColour)
	}
	g.p32(fadeTo, menuPalettes)
	g.p8(fadeLeft, fadeFull+6)
	g.p8(fadeSpeed, 2)
}

// fadeOn fades to other colours from those that it faded to before.
func (g *Game) fadeOn(to uint32) {
	g.p32(fadeFrom, g.d32(fadeTo))
	g.p32(fadeTo, to)
	g.p8(fadeLeft, fadeFull)
}

// mixColours sets n values between two palettes.
func (g *Game) mixColours(to, n uint32) {
	of := uint16(min(g.d8(fadeLeft), fadeFull))
	from, next := g.mem[g.d32(fadeFrom):], g.mem[g.d32(fadeTo):]
	for i := range n {
		g.mem[to+i] = uint8((uint16(from[i])*of + uint16(next[i])*(fadeFull-of)) >> 6)
	}
}

// fadeMenu does a step of it. After the last one of fading out, the menu is
// done (3325h).
func (g *Game) fadeMenu() {
	left := g.d8(fadeLeft)
	if left == 0 {
		if g.d8(fadesOut) == 1 {
			g.p8(menuDone, 1)
		}
		return
	}
	left -= g.d8(fadeSpeed)
	if int8(left) < 0 {
		left = 0
	}
	g.p8(fadeLeft, left)
	g.mixColours(menuColours, 3*menuInks)
}

func (g *Game) sendColours(from, n uint32) {
	g.c.Out(colourPort, 0)
	for _, x := range g.mem[from : from+n] {
		g.c.Out(colourPort+1, x)
	}
}

func (g *Game) sendMenuColours() {
	if int8(g.d8(fadeLeft)) >= 0 {
		g.sendColours(menuColours, 3*menuInks)
	}
}

// nextColours goes to the next palette after 300 frames. The ninth is white,
// and behind it comes the next kind of figures (36F4h).
func (g *Game) nextColours() {
	left := g.d16(coloursLeft) - 1
	g.p16(coloursLeft, left)
	if left != 0 || g.d8(fadesOut) == 1 {
		return
	}
	number := g.d8(coloursNumber)
	if number == lastColours {
		g.nextFigure()
		if g.d8(fadesOut) == 1 {
			return
		}
		number = 0
	}
	if number == 1 {
		g.p8(fadeSpeed, 4)
	}
	g.fadeOn(menuPalettes + 3*menuInks*uint32(number))
	number++
	g.p8(coloursNumber, number)
	g.p16(coloursLeft, 300)
	if number == lastColours {
		g.p8(fadeSpeed, 4)
		g.p16(coloursLeft, 17)
	}
}

// figures gives the file of the kind that figureKind says.
func (g *Game) figures() uint16 {
	kind := g.d8(figureKind)
	if kind >= 3 {
		kind = 0
	}
	g.p8(figureKind, kind)
	return g.d16(figureFiles + 2*uint32(kind))
}

// nextFigure makes the pattern of the next kind, while the old picture stays
// with its text.
func (g *Game) nextFigure() {
	g.makePattern(g.figures(), func(row int) {
		if row%16 != 0 {
			return
		}
		g.register(sequencerPort, 2, 0x0F)
		g.menuFrame()
		g.p16(menuShown, g.d16(menuDrawn))
		g.redrawPage()
		g.askMenuDriver(drvPoll)
	})
	g.drawPattern(g.turnCredits)
	g.p16(menuShown, g.d16(menuDrawn))
	g.setStart(g.d16(menuShown))
	g.askMenuDriver(drvPoll)
	g.menuFrame()
	g.sendMenuColours()
	g.showNext()
	g.textMode()
	g.drawPage()
	g.p8(fadeSpeed, 2)
	g.p8(coloursNumber, 0)
	g.p8(figureKind, g.d8(figureKind)+1)
}

// makePattern puts the pictures of a kind side by side into the video memory,
// once for each shift. A file has its four planes in turns, row by row.
// between, if set, runs after each row (26FDh, 263Bh, 2789h).
func (g *Game) makePattern(file uint16, between func(row int)) {
	pictures := g.c.Mem[g.c.Base(file)+figureHead:]
	g.register(graphicsPort, 3, 0)
	for plane := range uint32(4) {
		for row := range 4 * bandRows {
			g.screen(plane)
			from := pictures[(row%bandRows*4+int(plane))*patternRow:][:patternRow]
			shift := row / bandRows * 2
			to := patternStart + uint32(row*patternRow)
			for i, b := range from {
				g.put(to+uint32(i), b<<shift|from[(i+1)%patternRow]>>(8-shift))
			}
			if between != nil {
				between(row)
			}
		}
	}
	g.register(sequencerPort, 2, 0) // the first text after it is not drawn
}

// keepPlaces remembers where in the pattern the last pictures began, for
// each band of 32 rows (31DEh).
func (g *Game) keepPlaces() {
	copy(g.mem[copySeen:copySeen+14], g.mem[copySeen+2:copySeen+16])
	last := bands * 2
	for i := uint32(0); i < uint32(last)-2; i += 2 {
		row := g.d16(rowsSeen+i+2) + g.d16(turned)
		if row >= 4*bandRows {
			row -= 4 * bandRows
		}
		g.p16(rowsSeen+i, row)
	}
	g.p16(rowsSeen+uint32(last)-2, g.d16(rowsSeen+uint32(last)))
}

// movePattern draws the 32 rows that come into the picture next: the picture
// goes up by 32 rows, which the pattern hides, and the figures turn in every
// third (2C55h).
func (g *Game) movePattern() {
	at := g.d16(swing) + 2
	if at >= 0x300 {
		at -= 0x300
	}
	g.p16(swing, at)
	const below = menuRows * menuRow
	left := g.d8(figureWait) - 1
	if left != 0 {
		g.p8(figureWait, left)
		g.drawBand(below)
		g.p16(turned, 0)
		g.scrollMenu(bandRows * menuRow)
		return
	}
	g.p16(figureFrame, (g.d16(figureFrame)+1)%32)
	g.drawBand(below + 4)
	g.p16(turned, 4)
	g.scrollMenu(bandRows*menuRow + 4)
	g.p8(figureWait, 3)
}

// drawBand draws them at both places in the video memory.
func (g *Game) drawBand(below uint16) {
	to := g.d16(menuNext) + below
	place := g.d8(swings + uint32(g.d16(swing)))
	column := g.d16(figureFrame)*4 + uint16(place>>3)
	if column >= 4*bandRows {
		column -= 4 * bandRows
	}
	shifted := g.d16(shiftedCopies + 2*uint32(place&7))
	g.p16(rowsSeen+2*bands, column)
	g.p16(copySeen+2*bands, shifted+patternStart)
	from := column + shifted + patternStart
	video := g.c.Video
	for x := range uint16(menuRow) {
		for y := range uint16(bandRows) {
			b := video.Read(from + x + y*patternRow)
			video.Write(to+x+y*menuRow, b)
			video.Write(to+x+y*menuRow-screenSize, b)
		}
	}
}

func (g *Game) scrollMenu(by uint16) {
	at := g.d16(menuNext)
	g.p16(menuDrawn, at)
	at += by
	if at >= menuEnd {
		at -= screenSize
		g.p8(screenWraps, 0)
		g.p8(cursorHidden, g.d8(cursorHidden)^1)
	} else {
		g.p8(screenWraps, g.d8(screenWraps)+1)
	}
	g.p16(menuNext, at)
}
