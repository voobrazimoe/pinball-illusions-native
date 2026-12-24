package port

// boot is the whole program: options, intro, the menu and the tables chosen
// there (2A3h). The host leaves it by a panic, at the latest when the player
// quits.
func (g *Game) boot() {
	const (
		dataSelector = 0x2A1
		command      = 0x86C // the first word of the command line
		openFiles    = 0x08
		readRecord   = 0x07
		interrupts   = 0x21
		keyboardOff  = 0x02
		thanks       = 0x7B4 // a text
		hostIntro    = 0x335 // the host chooses a table instead of the menu
		hostLeft     = 0x34F
	)
	c := g.c
	g.p16(dataSelector, c.DS)

	g.service(pmaxSystem, commandLine)
	line := c.Mem[c.Base(c.AX())+c.EDX:]
	for line[0] == ' ' {
		line = line[1:]
	}
	at := uint32(command)
	for ; line[0] != 0 && line[0] != ' ' && line[0] != '/'; line = line[1:] {
		g.p8(at, line[0])
		at++
	}
	g.p8(at, 0)
	c.SetCX(c.DS)
	c.EDX = command
	g.service(pmaxFiles, openFiles)
	c.EDX = options
	g.service(pmaxFiles, readRecord)

	if !g.start() {
		return
	}
	g.findMode()
	c.Out(interrupts, c.In(interrupts)|keyboardOff)
	g.loading()
	g.firstScores()
	if !c.Hook(hostIntro) {
		g.playIntro()
		c.SetAL(g.menu())
	}
	for {
		table := c.AL()
		if int(table) >= len(modules) {
			break
		}
		g.loading()
		g.playTable(table + 1)
		c.Hook(hostLeft)
		g.silentMenu()
		c.SetAL(g.menu())
	}
	g.lockCD(false)
	c.Out(interrupts, c.In(interrupts)&^keyboardOff)
	c.EDX = thanks
	c.SetAH(9)
	c.Int(0x21)
}

// firstScores fills the high scores when there are none (46Eh).
func (g *Game) firstScores() {
	const (
		scores = options + 7
		first  = 0x8AC
		size   = 200
	)
	if n := g.d8(scores); n == 0 || n == 0xFF {
		copy(g.mem[scores:][:size], g.mem[first:])
	}
}

// findMode looks for the card's own mode with the lines of the resolution,
// unless the options have it from the last time (753h).
func (g *Game) findMode() {
	const (
		linesWanted = 0x5FE // the number of lines, as the BIOS puts it
		modeTried   = 0x5FD
		firstOwn    = 0x14
		lastOwn     = 0x7F
	)
	number := g.d8(optionMode)
	if videoModes[number].columns == 0 {
		return
	}
	lines := 2*number + 1
	g.p8(linesWanted, lines)
	if n := g.d8(optionBIOS); n != 0 {
		g.c.SetAX(uint16(n))
		g.c.Int(0x10)
		if g.modeHas(lines) {
			return
		}
	}
	found := false
	for n := uint8(firstOwn); n <= lastOwn && !found; n++ {
		g.p8(modeTried, n)
		for i, v := range []uint8{0x11, 0x11, 0x1B, 0x25} { // a colour to know it by
			g.c.Out(colourPort+uint16(min(i, 1)), v)
		}
		g.c.SetAX(uint16(n))
		g.c.Int(0x10)
		if found = g.modeHas(lines); found {
			g.p8(optionBIOS, n)
		}
	}
	if !found {
		g.p8(optionMode, 0)
	}
	g.saveOptions()
}

// modeHas asks the BIOS whether the mode has 256 colours and the lines
// (65Ch). The original also looks at the card's registers.
func (g *Game) modeHas(lines uint8) bool {
	const (
		realMemory = 0x13 // that the BIOS can write to
		state      = 0x1B
		colours    = 0x27
		linesAt    = 0x2A
	)
	c := g.c
	g.service(pmaxSystem, realMemory)
	c.SetES(c.AX())
	answer := c.Mem[c.ESB:]
	answer[colours], answer[colours+1], answer[linesAt] = 0, 0, 0
	c.SetBX(0)
	c.SetDI(0)
	c.SetAH(state)
	c.Int(0x10)
	return answer[colours] == 0 && answer[colours+1] == 1 && answer[linesAt] == lines
}

// loading shows the word while files are read (49Ah).
func (g *Game) loading() {
	const (
		packed    = 0x974
		escapeAt  = 5
		size      = 0x13EA
		palette   = 10
		pixels    = palette + 0x300
		pixelsTo  = 0xA916
		pixelSize = 4 * 0x438
		mode13    = 0x13
		rowWords  = 30
		above     = 0x109
		selectors = 0x04 // another allocateBlock
		retraces  = 15
		inRetrace = 8
	)
	c := g.c
	c.SetAX(mode13)
	c.Int(0x10)
	g.register(crtcPort, 0x13, rowWords)
	g.register(crtcPort, 0x09, 0x40)
	g.splitScreen(above)
	for range retraces {
		for c.In(statusPort)&inRetrace == 0 {
		}
		for c.In(statusPort)&inRetrace != 0 {
		}
	}

	c.EBX = size
	g.service(pmaxMemory, selectors)
	block := c.AX()
	picture := c.Mem[c.Base(block):][:size]
	from := g.mem[packed:]
	escape := from[escapeAt]
	from = from[escapeAt+1:]
	for i := 0; i < size; {
		n, v := 1, from[0]
		if v == escape {
			n, v = int(from[1]), from[2]
			from = from[2:]
		}
		from = from[1:]
		for ; n > 0 && i < size; n-- {
			picture[i] = v
			i++
		}
	}

	c.Out(colourPort, 0)
	for _, v := range picture[palette:pixels] {
		c.Out(colourPort+1, v)
	}
	g.service(pmaxSystem, videoMemory)
	c.SetES(c.AX())
	for i, v := range picture[pixels:min(pixels+pixelSize, size)] {
		c.W8(c.ESB+pixelsTo+uint32(i), v)
	}
	g.free(block)
}
