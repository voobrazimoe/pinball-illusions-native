package port

// The tables run in one of four video modes, all of them with four planes as
// in mode X: a row of a plane has 84 bytes. The display is on top, by the
// line compare; the table below scrolls.

// Ports of the video card.
const (
	attributePort = 0x3C0
	miscPort      = 0x3C2
	sequencerPort = 0x3C4
	colourPort    = 0x3C8
	miscRead      = 0x3CC
	crtcPort      = 0x3D4
	statusPort    = 0x3DA
)

func (g *Game) register(port uint16, index, value uint8) {
	g.c.Out(port, index)
	g.c.Out(port+1, value)
}

func (g *Game) registers(port uint16, of [][2]uint8) {
	for _, r := range of {
		g.register(port, r[0], r[1])
	}
}

// change writes a register with the bits of keep left as they are.
func (g *Game) change(port uint16, index, keep, value uint8) {
	g.c.Out(port, index)
	g.c.Out(port+1, g.c.In(port+1)&keep|value)
}

// attribute writes a register of the attribute controller, which takes the
// index and the value at one port.
func (g *Game) attribute(index, value uint8) {
	const pictureOn = 0x20
	g.c.In(statusPort) // the index is next
	g.c.Out(attributePort, index|pictureOn)
	g.c.Out(attributePort, value)
}

// videoMode is what the original has a routine for (9743h, 97A4h, 9822h, 96E7h).
type videoMode struct {
	split   uint16 // the line where the display begins
	above   uint16 // rows that should be seen above the ball
	most    uint16 // the last row that can be on top
	timer   uint32 // for the sound driver's timer: how long a frame takes
	left    uint32 // where a row of the display begins, in bytes
	columns uint8  // of characters, in the SVGA modes
}

var videoModes = [...]videoMode{
	{split: 318, above: 127, most: 282, timer: 0xE898, left: 2},              // 360x350
	{split: 448, above: 179, most: 152, timer: 0xEEEE, left: 2, columns: 80}, // 640x480
	{split: 568, above: 227, most: 32, timer: 0xF258, left: 2, columns: 100}, // 800x600
	{split: 416, above: 83, most: 392, timer: 0xDDDD},                        // 320x240
}

const (
	mode320 = 3

	optionMode = 0xA2 // of the options' record,
	optionBIOS = 0xA3 // and the BIOS's number for an SVGA mode

	frameTimer  = 0x9B8E
	displayLeft = 0xB922
)

// setMode switches to the mode of the options.
func (g *Game) setMode() {
	number := g.d8(optionMode)
	mode := videoModes[number]
	if mode.columns != 0 {
		g.setSVGA(mode.columns)
	} else {
		g.setModeX()
		if number != mode320 {
			g.set350Lines()
		}
	}
	const rowBytes = 0x13 // in words
	g.register(crtcPort, rowBytes, tableRow/2)
	g.splitScreen(mode.split)
	v := g.vars()
	g.p16(v+seenAbove, mode.above)
	g.p16(v+seenMost, mode.most)
	g.p32(frameTimer, mode.timer)
	g.p32(displayLeft, mode.left)
}

// setModeX sets 320x240 with four planes (3D39Fh, 3D3D4h).
func (g *Game) setModeX() {
	const (
		mode13   = 0x13
		lines480 = 0xC0
	)
	g.c.SetAX(mode13)
	g.c.Int(0x10)
	g.change(sequencerPort, 4, 0xF6, 0) // planes, not chains of four
	g.unlock()
	g.registers(crtcPort, [][2]uint8{{0x06, 0x0D}, {0x07, 0x3E}, {0x09, 0xC0}, {0x10, 0xEA}, {0x11, 0x0C},
		{0x12, 0xDF}, {0x14, 0}, {0x15, 0xEA}, {0x16, 0x06}, {0x17, 0xE3}})
	g.c.Out(miscPort, g.c.In(miscRead)|lines480)
}

// set350Lines makes that 360x350, of which 336 columns are seen (9444h).
func (g *Game) set350Lines() {
	g.register(sequencerPort, 4, 6)
	g.register(sequencerPort, 2, 0x0F)
	g.c.Out(miscPort, 0xA7)
	g.unlock()
	g.registers(crtcPort, [][2]uint8{{0x00, 0x6B}, {0x02, 0x5A}, {0x03, 0x8E}, {0x04, 0x5C}, {0x05, 0x88},
		{0x06, 0xBF}, {0x07, 0x1F}, {0x09, 0x40}, {0x10, 0x83}, {0x12, 0x5D}, {0x13, 0x2A}, {0x14, 0x0F},
		{0x15, 0x63}, {0x16, 0xBA}, {0x17, 0xE3}, {0x01, 0x53}, {0x11, 0xA5}})
}

// unlock lets the first registers of the CRT controller be written.
func (g *Game) unlock() { g.change(crtcPort, 0x11, 0x7F, 0) }

// setSVGA sets the mode that the options found, with four planes and the 336
// columns in the middle.
func (g *Game) setSVGA(columns uint8) {
	const (
		lastBIOS   = 0x13 // above it are the card's own modes
		vesaMode   = 0x4F02
		wideColumn = 0x96 // a register from here on counts half characters
	)
	c := g.c
	if n := g.d8(optionBIOS); n > lastBIOS {
		c.SetAX(uint16(n))
	} else {
		c.SetBX(0x100 | uint16(n))
		c.SetAX(vesaMode)
	}
	c.Int(0x10)
	g.unlock()
	g.register(sequencerPort, 4, 6)
	g.change(crtcPort, 0x17, 0xFF, 0x40)
	g.change(crtcPort, 0x14, 0xBF, 0)

	read := func(index uint8) uint8 { c.Out(crtcPort, index); return c.In(crtcPort + 1) }
	last := uint8(0x29)
	if read(1) > wideColumn {
		last = 0x53
	}
	g.register(crtcPort, 1, last)
	left := (columns - tableRow/2) / 2
	from := read(4)
	if from >= wideColumn {
		left *= 2
	}
	g.register(crtcPort, 4, from-left)
	to := read(5)
	g.register(crtcPort, 5, (to-left)&0x1F|to&0xE0)
}

// splitScreen has the video memory begin anew at a line (3D320h).
func (g *Game) splitScreen(line uint16) {
	g.unlock()
	g.register(crtcPort, 0x18, uint8(line)-1)
	g.change(crtcPort, 0x07, 0xEF, uint8(line>>8&1)<<4)
	g.change(crtcPort, 0x09, 0xBF, uint8(line>>9&1)<<6)
}

// setStart has the picture begin at an address of the video memory.
func (g *Game) setStart(at uint16) {
	g.register(crtcPort, 0x0C, uint8(at>>8))
	g.register(crtcPort, 0x0D, uint8(at))
}

// measureRefresh sets the frames per second, from the timer of the PC, but
// not above 61 (9265h).
func (g *Game) measureRefresh() {
	const (
		timerPort = 0x40
		clock     = 0x1234DC // ticks per second
		most      = 61
	)
	low := uint16(g.c.In(timerPort))
	ticks := -(low | uint16(g.c.In(timerPort))<<8) // it counts down from 0
	g.p16(refresh, uint16(min(clock/uint32(ticks), most)))
}

// tablePalette points to the 256 colours, in 8 bits each.
const tablePalette = 0xF434

// setColours sets them all, faded to of/32.
func (g *Game) setColours(of uint16) {
	a := g.d32(tablePalette)
	g.c.Out(colourPort, 0)
	for _, x := range g.mem[a : a+3*256] {
		g.c.Out(colourPort+1, uint8(uint16(x)*of/fadeSteps)>>2)
	}
}

const fadeSteps = 32

// tableRetrace is the original's wait for the retrace while a table is faded.
const tableRetrace = 0x3D372

// fadeIn brings up the table's colours, all but the last step (A654h).
func (g *Game) fadeIn() {
	const (
		displayInks = 0xBA83 // the four colours of the display,
		firstInk    = 0xFC   // which are the last ones
	)
	g.showLayers()
	copy(g.mem[g.d32(tablePalette)+3*firstInk:][:3*4], g.mem[displayInks:])
	for of := range uint16(fadeSteps) {
		g.c.Hook(tableRetrace)
		g.setColours(of)
	}
}

// fadeOut does the reverse (A6B4h).
func (g *Game) fadeOut() {
	volume := uint16(0xFF)
	for of := uint16(fadeSteps); of > 0; of-- {
		g.c.Hook(tableRetrace)
		g.setColours(of)
		volume -= 8
		g.c.SetBX(volume)
		g.driver(drvPoll)
	}
}

// Files with pictures of eight bit planes have the planes side by side.
const (
	tablePicture = 0xF430 // points to that of the table
	pictureBytes = 48     // of a row in a plane
)

// drawTable draws the table and keeps its picture (933Fh, 93FBh).
func (g *Game) drawTable() bool {
	if !g.allocate(pictureSelector, planeSize*4) {
		return false
	}
	keep := g.c.Mem[g.layer(pictureSelector):]
	file := g.mem[g.d32(tablePicture):]
	for plane := range uint32(4) {
		g.screen(plane)
		for y := range uint32(tableHeight) {
			row := file[y*8*pictureBytes:]
			for i := range uint32(tableRow) {
				x := 4*i + plane
				colour := uint8(0)
				for bit := range uint32(8) {
					colour |= row[bit*pictureBytes+x/8] << (x & 7) >> 7 << bit
				}
				keep[plane*planeSize+y*tableRow+i] = colour
				g.put(tableStart+y*tableRow+i, colour)
			}
		}
	}
	return true
}

// The sound driver calls two routines once per frame: one to count it
// (B99Ch), and one in the retrace, which moves the picture (B9B9h).

func (g *Game) countFrame() { g.p16(blinkPhase, g.d16(blinkPhase)+1) }

func (g *Game) moveScreen() {
	const panning = 0x13
	g.p8(frameDone, 0xFF)
	nudge := g.s16(g.vars() + nudgeX)
	start := g.d16(displayStart)
	switch {
	case g.d8(optionMode) != mode320:
		if nudge != 0 {
			start += tableRow
		}
	case nudge > 0:
		g.attribute(panning, 6)
	case nudge < 0:
		g.attribute(panning, 2)
	default:
		g.attribute(panning, 4)
	}
	g.setStart(start)
}
