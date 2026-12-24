package port

import "encoding/binary"

// The page with information about a table: text on the left, a picture and the
// high scores on the right, in 304x224 dots and 256 colours. All of it
// comes letter by letter and tile by tile.

const (
	infoFile = 0x3B4B
	infoFont = 0x3B4D

	infoFade    = 0x5767 // the colours now,
	infoColours = 0x5A67 // and those of the page
	infoInks    = 128    // are used
	whiteInks   = 0x8A3C
	infoRow     = 4 * infoBytes
	infoBytes   = 76 // of a plane
	infoLine    = 12 // rows of a line of text
	bodyStart   = 3*infoRow + 4

	tileOrder = 0x4A1B
	greetings = 0x46AF
)

// showInfo does that for the table at the cursor, until Esc (4504h).
func (g *Game) showInfo() {
	const (
		pointers   = 4 // in the file, to a page for each table
		palette    = 0x0A
		picture    = 0x30A
		text       = 0x430A
		nameColumn = 168
		pointsEnd  = 296
		scoresTop  = 12 * infoLine // rows
	)
	g.setInfoMode()
	g.askMenuDriver(drvPoll)
	cursor := uint32(g.d8(tableCursor))
	file := g.c.Mem[g.c.Base(g.d16(infoFile)):]
	page := file[binary.LittleEndian.Uint32(file[pointers+4*cursor:]):]
	g.drawFrame()
	copy(g.mem[infoColours:], page[palette:][:3*256])
	g.fadeInfoIn()

	body := typist{text: page[text:], at: bodyStart, left: 4, width: 160}
	scores := g.mem[optionScores+cursor*scoresBytes:]
	names, points := scoreTexts(scores)
	name := typist{text: names, at: scoresTop*infoRow + nameColumn, left: nameColumn}
	number := typist{text: points, at: scoresTop*infoRow + pointsEnd, left: pointsEnd}
	body.measure(g)
	tile := 0
	drawTile := func() {
		if tile < 256 {
			g.drawTile(page[picture:], g.d8(tileOrder+uint32(tile)))
			tile++
		}
	}
	g.untilEscape(func() {
		drawTile()
		body.typeWrapped(g)
		name.typeLine(g, false)
		number.typeLine(g, true)
		drawTile()
		body.typeWrapped(g)
		drawTile()
		body.typeWrapped(g)
	})
	g.leaveInfo()
	g.backToMenu()
}

// showGreetings is a hidden page of the authors (4871h).
func (g *Game) showGreetings() {
	g.setInfoMode()
	g.askMenuDriver(drvPoll)
	clear(g.mem[infoColours:][:3*256])
	g.fadeInfoIn()
	g.drawFrame()
	body := typist{text: g.mem[greetings:], at: bodyStart, left: 4, width: 296}
	body.measure(g)
	g.untilEscape(func() {
		body.typeWrapped(g)
		body.typeWrapped(g)
	})
	g.p8(fadeSpeed, 2)
	g.leaveInfo()
	g.fadeMenu()
	g.backToMenu()
}

// fadeInfoIn sets the text's and the frame's colours, and begins.
func (g *Game) fadeInfoIn() {
	const textInk = infoColours + 3
	g.setInfoGround(infoColours)
	for i := range uint32(3) {
		g.p8(textInk+i, 0x3F)
	}
	g.p32(fadeFrom, whiteInks)
	g.p32(fadeTo, infoColours)
	g.p8(fadeLeft, fadeFull)
}

// setInfoGround sets the border's colour to a dark blue.
func (g *Game) setInfoGround(palette uint32) {
	const colour = 16
	copy(g.mem[palette+3*colour:], []byte{0, 0, 0x10})
}

func (g *Game) untilEscape(frame func()) {
	const escape = 0x01
	for g.d8(quitChosen) != 1 {
		g.askMenuDriver(drvPoll)
		frame()
		if g.takeKey() == escape {
			g.p8(quitChosen, 1)
		}
		g.fadeInfo()
	}
	g.p8(quitChosen, 0)
	g.p8(fadesOut, 0)
}

// fadeInfo does a step of fading, and shows it in the next frame.
func (g *Game) fadeInfo() {
	if int8(g.d8(fadeLeft)) >= 0 {
		g.mixColours(infoFade, 3*infoInks)
		g.p8(fadeLeft, g.d8(fadeLeft)-g.d8(fadeSpeed))
	}
	g.menuFrame()
	g.sendColours(infoFade, 3*infoInks)
}

// leaveInfo fades out and goes back to the mode of the menu.
func (g *Game) leaveInfo() {
	g.p32(fadeFrom, infoColours)
	g.p32(fadeTo, whiteInks)
	g.p8(fadeLeft, fadeFull)
	for more := true; more; more = int8(g.d8(fadeLeft)) >= 0 {
		g.askMenuDriver(drvPoll)
		g.fadeInfo()
	}
	g.setTextMode()
	g.startScroll()
	g.startColours(true)
}

// backToMenu starts the menu's picture anew, with the next kind of figures.
func (g *Game) backToMenu() {
	g.splitScreen(menuSplit)
	g.sendMenuColours()
	g.copyMode()
	g.textMode()
	g.fillLine()
	g.p8(fadesOut, 0)
	g.p8(menuDone, 0)
	g.p8(figureKind, g.d8(figureKind)+1)
	g.makePattern(g.figures(), func(row int) {
		if row%bandRows == bandRows-1 {
			g.askMenuDriver(drvPoll)
		}
	})
}

// setInfoMode clears the screen and has a byte for each dot (4214h).
func (g *Game) setInfoMode() {
	next := func() {
		g.menuFrame()
		g.askMenuDriver(drvPoll)
	}
	next()
	g.p16(menuShown, 0)
	g.register(graphicsPort, 8, 0xFF)
	g.register(graphicsPort, 5, 0)
	g.register(graphicsPort, 3, 0)
	g.register(sequencerPort, 2, 0x0F)
	const part = 0x2000
	for i := range uint32(8) {
		for a := range uint32(part) {
			g.put(i*part+a, 0)
		}
		next()
	}
	g.menuFrame()
	g.sendColours(whiteInks, 3*infoInks)
	g.askMenuDriver(drvPoll)
	next()
	g.p8(textScreen, 0)
	next()
	g.menuFrame()
	g.registers(sequencerPort, [][2]uint8{{0, 0}, {1, 1}, {2, 0x0F}, {4, 6}, {0, 3}})
	g.register(crtcPort, 0x11, 0x0E)
	for i, v := range [...]uint8{0x5F, 0x4B, 0x4F, 0x9F, 0x53, 0x00, 0x0E, 0x3E, 0x00, 0x41, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x31, 0xD7, 0x0C, 0xBF, 0x26, 0x00, 0xD6, 0xF8, 0xE3, 0xFF} {
		g.register(crtcPort, uint8(i), v)
	}
	g.attribute(0x10, 0x41)
	g.setGraphics(0x40)
	g.askMenuDriver(drvPoll)
	next()
}

func (g *Game) setGraphics(mode uint8) {
	for i, v := range [...]uint8{0, 0, 0, 0, 0, mode, 5, 0x0F, 0xFF} {
		g.register(graphicsPort, uint8(i), v)
	}
}

// setTextMode goes back to 16 colours (4357h).
func (g *Game) setTextMode() {
	g.askMenuDriver(drvPoll)
	g.menuFrame()
	g.registers(crtcPort, [][2]uint8{{0x00, 0x2D}, {0x01, 0x25}, {0x02, 0x27}, {0x03, 0x8F}, {0x04, 0x2A},
		{0x05, 0x90}, {0x11, 0x2C}, {0x13, 0x17}, {0x17, 0xE3}})
	g.registers(sequencerPort, [][2]uint8{{1, 9}, {2, 0x0F}, {4, 6}})
	g.attribute(0x10, 1)
	g.setGraphics(0)
	g.clearVideo(2 * menuRow)
	g.p8(textScreen, 1)
}

// drawFrame draws a line around the page (43EFh).
func (g *Game) drawFrame() {
	const rows = 224
	g.register(sequencerPort, 2, 0x0F)
	for x := range uint32(infoBytes) {
		g.put(x, 1)
		g.put((rows-1)*infoBytes+x, 1)
	}
	for _, side := range [...]uint32{0, infoRow - 1} {
		g.screen(side)
		for y := range uint32(rows - 2) {
			g.put((y+1)*infoBytes+side/4, 1)
		}
	}
}

// drawTile draws 8x8 dots of the picture, which has 16x16 of these (3DD7h).
func (g *Game) drawTile(picture []byte, number uint8) {
	const (
		size = 8
		left = 168
		top  = 8
	)
	column, row := uint32(number&15)*size, uint32(number>>4)*size
	for plane := range uint32(4) {
		g.screen(plane)
		for y := range uint32(size) {
			for x := plane; x < size; x += 4 {
				g.put((top+row+y)*infoBytes+(left+column+x)/4, picture[(row+y)*16*size+column+x])
			}
		}
	}
}

// typist writes a text, a letter at a time.
type typist struct {
	text  []byte
	at    uint32 // the next dot
	left  uint32 // column of the lines
	width int    // where they are broken
	rest  uint8  // letters of this line
	done  bool
}

func (t *typist) newLine() {
	const line = infoLine * infoRow
	t.at = uint32(uint16((t.at/line+1)*line)) + t.left
}

// measure counts the letters that fit into the line, with the space or the
// line's end behind them (41A8h).
func (t *typist) measure(g *Game) {
	width, n, word := 0, uint8(0), uint8(0)
	for i := 0; ; i++ {
		switch t.text[i] {
		case 0:
			t.rest = n
			return
		case '\n':
			t.rest = n + 1
			return
		case ' ':
			word = n
		}
		n++
		width += int(g.letter(t.text[i]).width)
		if width >= t.width {
			t.rest = word + 1
			return
		}
	}
}

// typeWrapped types a letter of a text without line ends (3FF3h).
func (t *typist) typeWrapped(g *Game) {
	if t.rest == 0 {
		t.measure(g)
		t.newLine()
		return
	}
	if char := t.text[0]; char != '\n' {
		t.at += g.drawLetter(char, t.at)
	}
	t.text = t.text[1:]
	t.rest--
}

// typeLine types a letter of a list, backwards from its right end for back (40C1h,
// 412Ch).
func (t *typist) typeLine(g *Game, back bool) {
	if t.done {
		return
	}
	char := t.text[0]
	if char == 0 {
		t.done = true
		return
	}
	t.text = t.text[1:]
	switch {
	case char == '\n':
		t.newLine()
	case back:
		t.at -= uint32(g.letter(char).width)
		g.drawLetter(char, t.at)
	default:
		t.at += g.drawLetter(char, t.at)
	}
}

// letter is one of the small font: a word of dots for each row.
type letter struct {
	width, top uint8
	rows       []byte
}

func (g *Game) letter(char uint8) letter {
	font := g.c.Mem[g.c.Base(g.d16(infoFont)):]
	entry := font[4*int(char):]
	from, to := binary.LittleEndian.Uint16(entry), binary.LittleEndian.Uint16(entry[4:])
	return letter{entry[2], entry[3], font[from:max(from, to)]}
}

// drawLetter draws one and tells how wide it is (3B72h).
func (g *Game) drawLetter(char uint8, at uint32) uint32 {
	l := g.letter(char)
	at++
	for i := 0; i+1 < len(l.rows); i += 2 {
		dots := binary.BigEndian.Uint16(l.rows[i:])
		row := at + (uint32(l.top)+uint32(i/2))*infoRow
		for x := range uint32(16) {
			if dots<<x&0x8000 != 0 {
				g.screen(row + x)
				g.put((row+x)/4, 1)
			}
		}
	}
	return uint32(l.width)
}

// scoreTexts gives the names and, backwards, the points of a table's high
// scores (4442h, 448Bh).
func scoreTexts(scores []byte) (names, points []byte) {
	const count, scoreRecord = 5, 10
	for i := range count {
		record := scores[i*scoreRecord:][:scoreRecord]
		names = append(append(names, record[:3]...), '\n')
		start := len(points)
		for j, at := range [...]int{6, 7, 8, 9, 4, 5} {
			low, high := record[at]&15+'0', record[at]>>4+'0'
			switch j {
			case 1, 4: // in groups of three
				points = append(points, low, '.', high)
			case 3:
				points = append(points, '.', low, high)
			default:
				points = append(points, low, high)
			}
		}
		for len(points) > start && (points[len(points)-1] == '0' || points[len(points)-1] == '.') {
			points = points[:len(points)-1]
		}
		points = append(points, '\n')
	}
	names[len(names)-1], points[len(points)-1] = 0, 0
	return names, points
}
