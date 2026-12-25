package port

// A table is loaded, played and left again. The files are in the program's
// archive; the memory comes from its DOS extender, in blocks with a selector
// each.

// Services of the extender: the interrupt, and the function in AH.
const (
	pmaxMemory    = 0x92
	allocateBlock = 0x0A
	allocateFlat  = 0x09 // gives a linear address
	freeFlat      = 0x02
	freeBlock     = 0x05

	pmaxSystem   = 0x93
	getVector    = 0x03
	setVector    = 0x04
	videoMemory  = 0x05 // its selector
	copySelector = 0x08
	dropSelector = 0x0D
	commandLine  = 0x11

	pmaxFiles  = 0x94
	loadFile   = 0x01
	driverName = 0x05
	saveRecord = 0x06
)

func (g *Game) service(n byte, function uint8) {
	g.c.SetAH(function)
	g.c.Int(n)
}

// load reads the file with the name at name, and puts its selector at to.
func (g *Game) load(name, to uint32) (size uint32, ok bool) {
	g.c.EDX = name
	g.service(pmaxFiles, loadFile)
	if g.c.CF {
		return 0, false
	}
	g.p16(to, g.c.AX())
	return g.c.EDX, true
}

// allocate gets cleared memory, and puts its selector at to.
func (g *Game) allocate(to, size uint32) bool {
	g.c.EBX = size
	g.service(pmaxMemory, allocateBlock)
	if g.c.CF {
		return false
	}
	g.p16(to, g.c.AX())
	return true
}

func (g *Game) free(selector uint16) {
	g.c.SetBX(selector)
	g.service(pmaxMemory, freeBlock)
}

// offset is where a selector's memory lies in the program's data segment.
func (g *Game) offset(selector uint16) uint32 { return g.c.Base(selector) - g.c.DSB }

// Two lists of what to free after the table: selectors, and linear addresses.
const (
	selectorsEnd = 0xA121 // points behind the last
	selectorList = 0xA125
	blocksEnd    = 0xA1ED
	blockList    = 0xA1F1
	listBytes    = 200
)

func (g *Game) clearLists() {
	clear(g.mem[selectorList:][:listBytes])
	g.p32(selectorsEnd, selectorList)
	clear(g.mem[blockList:][:listBytes])
	g.p32(blocksEnd, blockList)
}

func (g *Game) keepSelector(s uint16) {
	end := g.d32(selectorsEnd)
	g.p16(end, s)
	g.p32(selectorsEnd, end+2)
}

func (g *Game) keepBlock(address uint32) {
	end := g.d32(blocksEnd)
	g.p32(end, address)
	g.p32(blocksEnd, end+4)
}

func (g *Game) freeLists() {
	for a := g.d32(selectorsEnd); a > selectorList; {
		a -= 2
		g.free(g.d16(a))
	}
	for a := g.d32(blocksEnd); a > blockList; {
		a -= 4
		g.c.EBX = g.d32(a)
		g.service(pmaxMemory, freeFlat)
	}
}

// Variables of the program. Those with a file or memory are selectors.
const (
	variables   = 0xCB3E // where vars is, for all tables
	tableNumber = 0xA311 // from 1
	tableIndex  = 0xCC22 // from 0
	dataCopy    = 0xA10B // the program's data segment

	tableModule  = 0xA10D
	moduleBase   = 0xA11D // its place in the data segment
	moduleRelocs = 0xB725
	videoGames   = 0xB195 // file of the video games' pictures

	fontFiles = 0x26EA3 // five
	fontSizes = 0x26EB7
	fontSheet = 0x26EAD

	driverFile     = 0x98A6
	driverSelector = driverEntry + 4
)

// tableDigits are where a file's name has the number of the table.
var tableDigits = [...]uint32{0xBBAD, 0x98DD, 0x98F1, 0x27927, 0x28CE9, 0x28E31, 0x28E4B, 0xB1A3}

// Tables with a file missing.
const (
	noDropShapes = 2
	noVideoGame  = 3
	oneModule    = 4
)

// playTable loads the table, plays until the player leaves it, and frees
// everything (A323h). The original works on copies of its selectors
// meanwhile.
func (g *Game) playTable(table uint8) {
	c := g.c
	data, code := c.DS, c.CS
	duplicate := func(selector uint16) uint16 {
		c.SetBX(selector)
		c.SetDX(0)
		c.ECX = 0xFFFFFFFF
		g.service(pmaxSystem, copySelector)
		return c.AX()
	}
	g.p16(dataCopy, duplicate(data))
	c.SetDS(g.d16(dataCopy))
	codeCopy := duplicate(code)
	c.SetCS(codeCopy)

	if g.loadTable(table) {
		g.tableLoop()
		g.fadeOut()
		g.releaseKeyboard()
		g.stopDriver()
		g.saveScores()
		g.freeTable()
	}

	c.SetCS(code)
	c.SetDS(data)
	c.SetES(0)
	c.SetFS(0)
	c.SetGS(0)
	for _, s := range []uint16{g.d16(driverFile), g.d16(dataCopy), codeCopy} {
		c.SetBX(s)
		g.service(pmaxSystem, dropSelector)
	}
}

// loadTable gets everything ready but the colours (A39Ch).
func (g *Game) loadTable(table uint8) bool {
	const (
		covered = 4 * tableRow * (tableHeight + 25)
		rows    = 600
		rowSize = tableRow / 2
	)
	g.service(pmaxSystem, videoMemory)
	g.p16(videoSelector, g.c.AX())
	g.clearLists()
	g.takeKeyboard()

	g.p32(regVars, variables)
	for _, a := range tableDigits {
		g.p8(a, '0'+table)
	}
	g.p16(tableIndex, uint16(table-1))
	g.p8(tableNumber, table)
	for i := range uint32(rows) {
		g.p16(variables+cellRows+2*i, uint16(i*rowSize))
	}
	g.p16(displayStart, 0)
	g.startDriver()

	const gamesName = 0xB19B
	ok := g.allocate(coverSelector, covered)
	if ok && table != noVideoGame {
		var size uint32
		size, ok = g.load(gamesName, videoGames)
		g.p32(videoGames+2, size)
	}
	if !ok || !g.loadDisplay() || !g.loadModule() {
		return false
	}
	g.takeOptions()
	g.takeScores()

	g.setMode()
	g.measureRefresh()
	g.setColours(0)
	if !g.drawTable() {
		return false
	}
	if g.d8(optionMode) == mode320 {
		const modeControl, split = 0x10, 0x61 // the display does not pan
		g.attribute(modeControl, split)
		g.attribute(0x13, 4)
	}
	g.displayColours(0xBA83)
	g.setBalls()
	g.setFlippers()
	if !g.loadPictures() || !g.loadFlippers() {
		return false
	}
	g.limitBalls()
	return true
}

// freeTable frees what loadTable got, in the original's order.
func (g *Game) freeTable() {
	table := g.d8(tableNumber)
	list := []uint32{lampFile, targetFile}
	if table != noDropShapes {
		list = append(list, shapeFile)
	}
	for i := range uint32(5) {
		list = append(list, fontSheet+2*i)
	}
	list = append(list, textLayer, textKept, animFile, pictureLayer, pictureKept)
	if table != noVideoGame {
		list = append(list, videoGames)
	}
	for _, a := range append(list, pictureSelector, tableModule, coverSelector, moduleRelocs) {
		g.free(g.d16(a))
	}
	g.freeLists()
}

// The keyboard's interrupt is the table's meanwhile.
const (
	keyboard    = 1      // interrupt 9
	keysBefore  = 0xA017 // its far address before
	tableKeys   = 0xA076
	nothingHeld = 0xA2C7
)

func (g *Game) takeKeyboard() {
	c := g.c
	c.SetBL(keyboard)
	g.service(pmaxSystem, getVector)
	g.p32(keysBefore, c.EDX)
	g.p16(keysBefore+4, c.ES)
	g.setKeyboard(c.CS, tableKeys)
	g.p8(nothingHeld, 0xFF)
}

func (g *Game) releaseKeyboard() { g.setKeyboard(g.d16(keysBefore+4), g.d32(keysBefore)) }

func (g *Game) setKeyboard(selector uint16, address uint32) {
	g.c.SetBL(keyboard)
	g.c.SetES(selector)
	g.c.EDX = address
	g.service(pmaxSystem, setVector)
}

// loadDisplay gets the display's layers, fonts and animations (2833Eh).
func (g *Game) loadDisplay() bool {
	const (
		videoCopy = 0x27D08
		animSize  = 0x278D4
		animName  = 0x2791F
	)
	g.service(pmaxSystem, videoMemory)
	g.p16(videoCopy, g.c.AX())
	for _, layer := range []uint32{textLayer, textKept, pictureLayer, pictureKept} {
		if !g.allocate(layer, displayWidth*displayRows) {
			return false
		}
	}
	names := [...]uint32{0x26EF7, 0x26F4C, 0x26FA1, 0x26FF6, 0x27046}
	for i, name := range names {
		size, ok := g.load(name, fontFiles+2*uint32(i))
		if !ok {
			return false
		}
		g.p32(fontSizes+4*uint32(i), size)
	}
	for i := range uint32(len(names)) {
		if !g.expandFont(fontFiles+2*i, g.d32(fontSizes+4*i), fontSheet+2*i) {
			return false
		}
	}
	size, ok := g.load(animName, animFile)
	g.p32(animSize, size)
	g.clearDisplay()
	return ok
}

// expandFont makes a byte of each dot, which has two bits in the file. Only
// the first one counts (270ADh).
func (g *Game) expandFont(file, size, sheet uint32) bool {
	if !g.allocate(sheet, 4*size) {
		return false
	}
	from, to := g.c.Mem[g.layer(file):][:size], g.c.Mem[g.layer(sheet):]
	for i, b := range from {
		for j := range 4 {
			if b<<(2*j)&0x80 != 0 {
				to[4*i+j] = 0xFF
			}
		}
	}
	g.free(g.d16(file))
	return true
}

// loadModule loads the table's module (B3F5h). It begins with pointers, which
// the program takes over. Some of them are to the name of a file instead.
func (g *Game) loadModule() bool {
	const (
		name      = 0xBBA3 // source\t00N.bpc
		extension = 0xBBAF
		size      = 0xA10F
		pointers  = 0xF3E4
		count     = 45

		isName, twoNames = 1 << 31, 1 << 30
	)
	copy(g.mem[extension:], "bpc")
	n, ok := g.load(name, tableModule)
	if !ok {
		return false
	}
	g.p32(size, n)
	base := g.offset(g.d16(tableModule))
	g.p32(moduleBase, base)
	copy(g.mem[extension:], "rel")
	if n, ok = g.load(name, moduleRelocs); !ok {
		return false
	}
	list := g.offset(g.d16(moduleRelocs))
	// relocated calls f for each address in the module.
	relocated := func(f func(at uint32)) {
		for i := range n / 4 {
			f(base + g.d32(list+4*i))
		}
	}
	relocated(func(at uint32) { g.p32(at, g.d32(at)+base) })
	for i := range uint32(count) {
		p := g.d32(base + 4*i)
		if p&isName != 0 {
			names := p &^ (isName | twoNames)
			if p, ok = g.loadPart(names, p&twoNames != 0); !ok {
				return false
			}
			relocated(func(at uint32) {
				if g.d32(at) == names {
					g.p32(at, p)
				}
			})
		}
		g.p32(pointers+4*i, p)
	}
	return true
}

// loadPart loads a file of the module's, or puts two together, whose names
// follow each other. It returns where it lies.
func (g *Game) loadPart(name uint32, two bool) (uint32, bool) {
	const first, second = 0xB721, 0xB723 // selectors, needed only here
	size, ok := g.load(name, first)
	if !ok {
		return 0, false
	}
	if !two {
		g.keepSelector(g.d16(first))
		return g.offset(g.d16(first)), true
	}
	for g.d8(name) != 0 {
		name++
	}
	more, ok := g.load(name+1, second)
	if !ok {
		return 0, false
	}
	g.c.EBX = size + more
	g.service(pmaxMemory, allocateFlat)
	block := g.c.EAX
	g.keepBlock(block)
	copy(g.c.Mem[block:][:size], g.c.Mem[g.layer(first):])
	copy(g.c.Mem[block+size:][:more], g.c.Mem[g.layer(second):])
	g.free(g.d16(first))
	g.free(g.d16(second))
	return block - g.c.DSB, true
}

// The options' record (docs/program.md).
const (
	options       = 0x9D
	optionBalls   = options
	optionAngle   = options + 1
	optionScroll  = options + 2
	optionMost    = options + 3
	optionTilt    = options + 4
	optionScores  = options + 7
	scoresBytes   = 50
	optionChoices = 0xB2C0 // tables of what they stand for
)

// takeOptions sets what the options say (B2E0h).
func (g *Game) takeOptions() {
	const (
		balls, angles   = optionChoices, optionChoices + 0x16
		scrolling, tilt = optionChoices + 4, optionChoices + 0xA
		waits           = optionChoices + 0xE
		saveSeconds     = 10
	)
	v := g.vars()
	choice := func(list, option uint32) uint16 { return g.d16(list + 2*uint32(g.d8(option))) }
	g.p16(v+lastBall, choice(balls, optionBalls))
	g.p16(v+gravityY, choice(angles, optionAngle))
	g.p16(v+scrollSlow, choice(scrolling, optionScroll))
	g.p16(v+tiltPerPush, choice(tilt, optionTilt))
	g.p16(v+gravityX, 0)
	g.p16(v+safeTime, saveSeconds)
	g.p16(v+waitState, choice(waits, optionMode))
	g.p16(v+ballCount, 1)
	g.p8(v+balls13+ballGone, 0)
}

// scores is where the record has those of the table.
func (g *Game) scores() []byte {
	return g.mem[optionScores+scoresBytes*uint32(g.d8(tableIndex)):][:scoresBytes]
}

func (g *Game) takeScores() { copy(g.mem[g.vars()+highScores:], g.scores()) }

// saveScores saves the record if there is a new high score (B3A1h).
func (g *Game) saveScores() {
	now := g.mem[g.vars()+highScores:][:scoresBytes]
	if string(now) == string(g.scores()) {
		return
	}
	copy(g.scores(), now)
	g.c.EDX = options
	g.service(pmaxFiles, saveRecord)
}

// limitBalls limits those in a multiball, for the two scripts of a table that
// have a number of them (B0E3h).
func (g *Game) limitBalls() {
	const (
		most    = 0xB13E // for each option
		wanted  = 0xB14E // by table, for two scripts, or 0
		scripts = 0xAC   // from the module's start
	)
	table := uint32(g.d8(tableNumber) - 1)
	limit := g.d32(most + 4*uint32(g.d8(optionMost)))
	for i := range uint32(2) {
		if n := min(limit, g.d32(wanted+8*table+4*i)); n != 0 {
			g.p16(g.d32(g.d32(moduleBase)+scripts+4*i)+2, uint16(n))
		}
	}
}

const (
	balls13   = 0x10AE // the records of the 13 balls, from vars
	ballList2 = 0x107A // and a second list of them
	ballsMost = 13
	ballNo    = 0x0A // from 1
)

// setBalls puts all balls to the plunger (B797h).
func (g *Game) setBalls() {
	v := g.vars()
	for i := range uint32(ballsMost) {
		b := ball{g, v + balls13 + i*ballSize}
		g.toLayer(b, false)
		b.p16(ballSlopeX, g.s16(v+gravityX))
		b.p16(ballSlopeY, g.s16(v+gravityY))
		g.p32(v+ballList+4*i, b.a)
		g.p32(v+ballList2+4*i, b.a)
		b.p8(ballNo, uint8(i+1))
		g.toPlunger(b)
	}
	g.p32(regBall, v+balls13+ballsMost*ballSize)
	g.p8(v+showScores, 0)
	g.p8(v+attractNow, 0)
	g.p32(v+playerRecord, records)
}

// setFlippers finds how far each goes from its two angles (B8AEh).
func (g *Game) setFlippers() {
	const list, unit = 0xF43C, 0x40
	for f := g.d32(list); g.d8(f) != 0; f += flipperStates {
		if g.d8(f) == flipperNone {
			continue
		}
		end := g.d16(f+flipperEnd) + uint16(len(g.angles(f))-1)
		end *= unit
		g.p16(f+flipperTurn, 0)
		g.p16(f+flipperEnd, end-1)
		if g.d16(f+flipperRight) == 1 {
			g.p16(f+flipperTurn, -end)
			g.p16(f+flipperEnd, -end)
			g.p16(f+flipperNow, 0xFFFF)
		}
	}
}

// loadPictures loads those of the lamps and targets (28C45h).
func (g *Game) loadPictures() bool {
	const lamps = 255
	for i := range uint32(lamps) {
		g.p8(lampWanted+i, 1)
		g.p8(lampDrawn+i, 1)
	}
	files := []struct{ name, selector uint32 }{{0x28CE1, lampFile}, {0x28E29, targetFile}, {0x28E43, shapeFile}}
	if g.d8(tableNumber) == noDropShapes {
		files = files[:2]
	}
	for _, f := range files {
		size, ok := g.load(f.name, f.selector)
		if !ok {
			return false
		}
		g.p32(f.selector+2, size)
	}
	return true
}

// tableLoop plays until the player leaves (B928h).
func (g *Game) tableLoop() {
	// The routine of each state. The original has them at BAD6h, but that of the
	// setup only after it added up the bytes of its intro.
	states := [...]uint32{stateAttract: 0x2A4F8, stateSetup: 0x2A976, stateNames: 0x2AA90, statePlay: 0x2B76E,
		stateBonus: 0x2BBC6, stateServe: 0x2B1DC, stateRelaunch: 0x2BAD5, stateAgain: 0x2BB3E, stateTilt: 0x2B716}
	g.resetDisplay()
	g.resetLamps(true)
	g.clearDisplay()
	g.setStart(tableStart)
	g.scrollShow()
	g.drawFlippers()
	g.restFlippers()
	g.lamps()
	g.blinkAll()
	g.fadeIn()

	v := g.vars()
	g.p8(v+attractNow, 1)
	g.setState(stateAttract)
	g.p8(v+leaveTable, 0)
	g.startMusic()
	for g.d8(v+leaveTable) == 0 {
		if g.AtRest != nil {
			g.AtRest()
			v = g.vars() // it may have put another game here
		}
		g.run(states[g.d16(v+gameState)])
	}
}
