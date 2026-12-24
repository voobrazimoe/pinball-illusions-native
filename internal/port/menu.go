package port

// The credits and the menu of the tables: text that scrolls over a moving
// pattern of cubes, tubes or rings. The picture has 304x224 dots in 16
// colours. The pattern goes to the video memory four times, shifted by two
// dots each, and is copied from there. The text has all four planes, and is
// drawn in two pictures that take turns: together they make smooth edges.

// Variables of the menu.
const (
	menuVideo     = 0x130F // selector of the video memory
	figureFiles   = 0x1311 // the pictures of the cubes, tubes and rings
	menuFont      = 0x1317
	menuData      = 0x131D // the program's data segment
	menuNext      = 0x131F // where the next picture is drawn,
	menuDrawn     = 0x1321 // where the last one is,
	menuShown     = 0x1323 // and what the card shows
	figureFrame   = 0x1325
	swing         = 0x1327 // place in swings
	figureWait    = 0x1329 // pictures until the figures turn
	textTurn      = 0x132A // of the two pictures of the text
	fadeLeft      = 0x132B // steps, or negative after the last one
	fadeSpeed     = 0x132C
	figureKind    = 0x132D
	shiftedCopies = 0x132E // where the pattern lies for each shift
	menuColours   = 0x13A4
	rowsSeen      = 0x150C // of the last eight pictures: the row and shift,
	copySeen      = 0x151C // and the copy of the pattern
	turned        = 0x152C // whether the figures turned: the bytes to go on
	menuCD        = 0x1534 // the CD plays, not the module
	fadeFrom      = 0x1540 // point to colours
	fadeTo        = 0x1544
	menuFrames    = 0x1548 // counts them
	pageShown     = 0x1890 // points to the page's record
	creditNext    = 0x1894 // points into credits
	credits       = 0x1898 // pages, up to a -1
	tablePages    = 0x18C8 // of the menu with the cursor on each table,
	infoPages     = 0x18D8 // on its information,
	blinkPages    = 0x18E8 // and with no cursor
	tableCount    = 0x18F8
	tableCursor   = 0x18F9
	cursorHidden  = 0x18FA
	infoChosen    = 0x18FB
	inMenu        = 0x18FC // and not the credits
	screenWraps   = 0x18FD // pictures since the memory's end was reached
	fadesOut      = 0x18FE
	quitChosen    = 0x18FF
	titleShown    = 0x1900 // pictures before the menu comes
	creditTime    = 0x1901
	keysTaken     = 0x1902
	keysTyped     = 0x1903
	creditsLeft   = 0x1904 // a key was pressed
	spaceSeen     = 0x1905
	menuTyped     = 0x1906 // the last 16 keys
	menuDone      = 0x1916
	coloursLeft   = 0x1917 // frames
	coloursNumber = 0x1919
	textScreen    = 0x191A // the picture moves
	menuPalettes  = 0x191B
	menuLastKeys  = 0x1538 // four
	swings        = 0x5289
	fromIntro     = 0x5DCF
	optionsNew    = 0x5E1C // to be saved
	menuDriver    = 0x8134 // a far pointer
	menuModule    = 0x6358
	keysBeforeOf  = 0x1532 // the interrupt before the menu, and its address
)

const (
	menuRow    = 46 // bytes of a row in the video memory,
	menuRows   = 224
	menuBytes  = 38 // of which these are seen
	menuStart  = 0xE60
	screenSize = 0x3644 // after it comes the same picture again
	menuEnd    = 0x44A4

	menuInks  = 17 // colours that change
	fadeFull  = 0x40
	noColours = 0x13D7 // black
	oneColour = 0x1371 // white

	bandRows     = 32
	bands        = menuRows / bandRows
	patternStart = 0x72A4
	patternRow   = 184
	patternSize  = 4 * bandRows * patternRow
	figureHead   = 0x3A // of the file

	titlePage = 0x1728
	noTable   = 0xFF
)

// Routines that the sound driver calls in the menu.
const (
	menuOnFrame   = 0x4C85
	menuOnRetrace = 0x4C93
)

// menu shows the credits and the menu, and tells which table is chosen, or
// noTable to quit (4CFBh).
func (g *Game) menu() uint8 {
	g.p16(menuData, g.c.DS)
	g.p8(optionsNew, 0)
	const infoBlack = noInks + 3*16 // the 17th colour is a dark blue
	g.p16(infoBlack, 0)
	g.p8(infoBlack+2, 0x10)
	g.p8(menuDone, 0)
	g.p8(fadesOut, 0)
	g.p8(figureKind, 1)
	g.takeMenuKeyboard()
	g.c.SetAX(0x0D) // 320x200 in 16 colours
	g.c.Int(0x10)
	g.setMenuMode()
	first := g.d8(fromIntro) == 1
	g.startColours(first)
	g.sendMenuColours()
	g.splitScreen(menuSplit)
	g.service(pmaxSystem, videoMemory)
	g.p16(menuVideo, g.c.AX())
	g.clearVideo(0x10000)
	g.startScroll()
	if !first {
		g.load(0x282B, menuFont)
	}
	g.attribute(0x11, 16) // the border's colour
	g.copyMode()
	g.textMode()
	g.fillLine()
	g.drawPages()

	g.p8(menuCD, 0)
	if !first {
		for i, name := range [...]uint32{0x4E87, 0x4ECA, 0x4F0C} {
			g.load(name, figureFiles+2*uint32(i))
		}
		g.load(0x4F52, infoFont)
		g.load(0x4FA3, infoFile)
		g.setCDVolume(0xFF)
		const track = 51
		g.startTrack(track)
		g.p8(menuCD, 1)
	}
	g.makePattern(g.d16(figureFiles), nil)
	g.menuCallback(drvFrame, menuOnFrame)
	g.c.ECX = 0x1999 // for the driver's timer: how long a frame takes
	g.menuCallback(drvScreen, menuOnRetrace)
	g.p8(fromIntro, 0)
	g.showCredits()
	g.chooseTable()

	quit := g.d8(quitChosen) == 1
	if !quit {
		g.chooseKeys()
	}
	g.askMenuDriver(drvSilent)
	if quit {
		g.register(sequencerPort, 2, 0x0F)
		g.register(graphicsPort, 5, 0)
		g.clearVideo(0x10000)
		g.c.SetAX(3) // text
		g.c.Int(0x10)
	}
	g.freeMenu()
	table := uint8(noTable)
	if !quit {
		table = g.d8(tableCursor)
	}
	if g.d8(optionsNew) == 1 {
		g.c.EDX = 0x9D
		g.service(pmaxFiles, saveRecord)
		g.p8(optionsNew, 0)
	}
	return table
}

func (g *Game) freeMenu() {
	g.c.SetBL(0)
	g.askMenuDriver(drvUnload)
	g.askMenuDriver(drvEnd)
	g.c.SetBX(g.d16(menuDriver + 4))
	g.service(pmaxSystem, dropSelector)
	g.askCD(cdStop)
	g.pages = nil
	for _, a := range [...]uint32{menuFont, figureFiles, figureFiles + 2, figureFiles + 4, infoFont, infoFile, menuModule} {
		g.free(g.d16(a))
	}
	g.setKeyboard(g.d16(keysBeforeOf), g.d32(menuKeysBefore))
}

// askMenuDriver calls the menu's own copy of the sound driver.
func (g *Game) askMenuDriver(function uint32) { g.driverAt(menuDriver, function) }

func (g *Game) menuCallback(function, routine uint32) {
	g.c.SetES(g.c.CS)
	g.c.EDX = routine
	g.askMenuDriver(function)
}

func (g *Game) countMenuFrame() { g.p32(menuFrames, g.d32(menuFrames)+1) }

func (g *Game) moveMenuScreen() {
	if g.d8(textScreen) == 1 {
		g.setStart(g.d16(menuShown))
	}
}

// menuFrame waits for the next one. When the CD's track is over, the module
// that was kept at its start takes its place (25BBh).
func (g *Game) menuFrame() {
	const (
		wait       = 0x25C6 // where the host takes over
		trackTicks = 0x280A
	)
	g.c.EAX = g.d32(menuFrames)
	g.c.Hook(wait)
	if g.d8(menuCD) != 1 {
		return
	}
	g.c.SetBL(0)
	g.c.SetCL(0)
	g.askMenuDriver(drvPlay)
	g.askMenuDriver(drvTicks)
	if int32(g.c.EAX) < trackTicks {
		return
	}
	g.p8(menuCD, 0)
	g.c.EBX = moduleFull
	g.askMenuDriver(drvVolume)
}

// showCredits shows the title and the credits until a key is pressed (38C6h).
func (g *Game) showCredits() {
	g.p32(pageShown, titlePage)
	g.p32(creditNext, credits)
	for _, a := range [...]uint32{inMenu, tableCursor, titleShown, creditsLeft} {
		g.p8(a, 0)
	}
	g.p8(creditTime, 20)
	for g.d8(titleShown) < 4 {
		g.menuPicture(g.turnCredits)
		if g.d32(menuLastKeys) == greetingKeys {
			g.p8(creditsLeft, 1)
		}
		if g.d8(menuDone) == 1 {
			break
		}
	}
}

// greetingKeys show a page of greetings: the last four are Tab,
// Caps Lock, Shift and Ctrl.
const greetingKeys = 0x0F3A2A1D

// chooseTable shows the menu until a table is chosen, and the information
// about tables (505Ch).
func (g *Game) chooseTable() {
	if g.d8(menuDone) == 1 {
		return
	}
	g.p8(tableCursor, 0)
	if g.d32(menuLastKeys) == greetingKeys {
		g.showGreetings()
		g.p8(infoChosen, 0)
	}
	for {
		g.p8(inMenu, 1)
		g.p8(menuDone, 0)
		for g.d8(menuDone) != 1 {
			g.menuPicture(g.turnMenu)
		}
		if g.d8(infoChosen) == 0 || g.d8(quitChosen) == 1 {
			return
		}
		g.showInfo()
		g.p8(infoChosen, 0)
	}
}

// menuPicture shows the last picture and draws the next.
func (g *Game) menuPicture(turnPage func()) {
	g.menuFrame()
	g.sendMenuColours()
	g.showNext()
	g.textMode()
	g.drawPage()
	g.nextColours()
	g.drawPattern(turnPage)
	g.askMenuDriver(drvPoll)
}

// drawPattern draws the pattern of the next picture, without text, and takes
// the keys.
func (g *Game) drawPattern(turnPage func()) {
	g.copyMode()
	g.keepPlaces()
	g.movePattern()
	g.fadeMenu()
	g.menuKeys()
	turnPage()
}

func (g *Game) showNext() {
	at := g.d16(menuNext)
	if g.d16(coloursLeft) == 1 && g.d8(coloursNumber) == lastColours {
		at = g.d16(menuDrawn) // it stays while a new pattern is made
	}
	g.p16(menuShown, at)
}

// turnCredits shows the next page after 30 pictures of the title or 32 of
// credits, and the title before the menu comes (3849h).
func (g *Game) turnCredits() {
	if g.d8(screenWraps) != 1 {
		return
	}
	if g.d8(quitChosen) != 1 && g.d8(creditsLeft) == 1 {
		if g.d32(pageShown) == titlePage {
			g.p8(titleShown, g.d8(titleShown)+1)
		}
		g.p32(pageShown, titlePage)
		return
	}
	t := g.d8(creditTime) + 1
	g.p8(creditTime, t)
	switch t & 0x1F {
	case 0:
		next := g.d32(creditNext)
		if int32(g.d32(next)) == -1 {
			next = credits
		}
		g.p32(pageShown, g.d32(next))
		g.p32(creditNext, next+4)
	case 0x1E:
		g.p32(pageShown, titlePage)
	}
}

// turnMenu shows the page with the cursor, which blinks (364Fh).
func (g *Game) turnMenu() {
	if g.d8(inMenu) != 1 || g.d8(screenWraps) != 1 {
		return
	}
	pages := uint32(tablePages)
	if g.d8(cursorHidden) == 1 {
		pages = blinkPages
	} else if g.d8(infoChosen) == 1 {
		pages = infoPages
	}
	g.p32(pageShown, g.d32(pages+4*uint32(g.d8(tableCursor))))
}

// takeKey gives the next key that was typed, or 0.
func (g *Game) takeKey() uint8 {
	taken := g.d8(keysTaken)
	if (taken^g.d8(keysTyped))&15 == 0 {
		return 0
	}
	g.p8(keysTaken, taken+1)
	return g.d8(menuTyped + uint32(taken&15))
}

// menuKeys does what the next key says (3492h).
func (g *Game) menuKeys() {
	const (
		escape = 0x01
		enter  = 0x1C
		space  = 0x39
		f1     = 0x3B
		f4     = 0x3E
		up     = 0x48
		left   = 0x4B
		right  = 0x4D
		down   = 0x50
	)
	key := g.takeKey()
	if g.d8(fadesOut) == 1 {
		return
	}
	leave := func(to uint32, speed uint8) {
		g.p8(fadeSpeed, speed)
		g.fadeOn(to)
		g.p8(fadesOut, 1)
	}
	cursor := g.d8(tableCursor)
	switch key {
	case escape:
		if g.d8(quitChosen) != 1 {
			g.p8(creditsLeft, 1)
			g.p8(quitChosen, 1)
			leave(noColours, 1)
		}
	case down:
		g.p8(tableCursor, min(cursor+1, g.d8(tableCount)-1))
	case up:
		g.p8(tableCursor, max(cursor, 1)-1)
	case right:
		g.p8(infoChosen, 1)
	case left:
		g.p8(infoChosen, 0)
	case enter, space:
		g.p8(spaceSeen, 1)
		g.p8(creditsLeft, 1)
		if g.d8(inMenu) == 1 {
			to := uint32(noColours)
			if g.d8(infoChosen) == 1 {
				to = oneColour
			}
			leave(to, 2)
		}
	case f1, f1 + 1, f1 + 2, f4:
		if g.d8(inMenu) == 1 {
			g.p8(tableCursor, key-f1)
			g.p8(infoChosen, 0)
			g.p8(spaceSeen, 1)
			g.p8(creditsLeft, 1)
			leave(noColours, 2)
		}
	}
}

const menuKeysBefore = 0x152E

func (g *Game) takeMenuKeyboard() {
	const (
		handler        = 0x340A
		interruptsMask = 0x21
	)
	c := g.c
	c.SetBL(keyboard)
	g.service(pmaxSystem, getVector)
	g.p32(menuKeysBefore, c.EDX)
	g.p16(keysBeforeOf, c.ES)
	g.setKeyboard(c.CS, handler)
	c.SetBL(keyboard)
	g.service(pmaxSystem, 9)
	c.Out(interruptsMask, c.In(interruptsMask)&0xFD)
	g.p8(keysTyped, 0)
	g.p8(keysTaken, 0)
}

// chooseKeys sets the letters of the keys for the high scores' names, by the
// country of the keyboard (50A9h).
func (g *Game) chooseKeys() {
	const (
		country = 0x15 // in two letters
		qwerty  = 0x5E21
		qwertz  = 0x5F22
		azerty  = 0x6023
	)
	c := g.c
	g.service(pmaxSystem, country)
	from := uint32(qwerty)
	switch string([]byte{c.AH(), c.AL()}) {
	case "BE", "FR":
		from = azerty
	case "HU", "YU", "SF", "SG", "CZ", "SL", "PL", "GR":
		from = qwertz
	}
	for i := range uint32(0x100) {
		key := g.d8(from + i)
		switch {
		case key < ' ' || key > 'z':
			key = 0xFF
		case key > '@':
			key &^= 'a' - 'A'
		}
		g.p8(nameKeys+i, key)
	}
}
