package port

import "encoding/binary"

// The intro: pictures and animations in time with a module, and then a sky
// with a text that scrolls, until a key is pressed.

// intro is what it keeps. A palette has 256 colours of three bytes.
type intro struct {
	from, to    *palette
	left, speed int8 // of a fade
	kept        palette
	paper, ink  palette // of the animations, on a red and on a white ground

	pictures  []byte
	animation []byte // what is left of it
	event     int    // the next one
	done      bool
}

type palette [3 * 256]uint8

const (
	introAt      = 0x7D0  // the animations in the video memory
	introPicture = 0x3CF0 // and the other pictures
	introAbove   = 0x2D50 // 50 rows more, which are empty
	introRow     = 80

	introAnimation = 0x6352 // selectors of the files
	introPictures  = 0x6356
	scrollFile     = 0x6348
	groundFile     = 0x634A
	skyFile        = 0x634C
)

var black, white palette

func init() {
	for i := range white {
		white[i] = 0x3F
	}
}

// Pictures in the file: places in its index.
const (
	animationPicture = 6
	fullPictures     = 0x300 // where the dots begin, after the palette
)

// playIntro shows it, and loads what the menu needs too (757Dh).
func (g *Game) playIntro() {
	g.lockCD(true)
	g.readTracks()
	g.p8(fromIntro, 1)
	const driverSetup = 0x80BC
	g.c.EDX = menuDriverName
	g.service(pmaxFiles, driverName)
	g.startMenuDriver(driverSetup)
	for _, f := range [...]struct{ name, to uint32 }{
		{0x75C2, figureFiles}, {0x75FF, figureFiles + 2}, {0x763C, figureFiles + 4},
		{0x767A, infoFont}, {0x76BB, infoFile}, {0x76FC, menuFont},
		{0x773D, introAnimation}, {0x7792, introPictures}, {0x77D1, scrollFile},
		{0x780F, groundFile}, {0x784B, skyFile},
	} {
		g.load(f.name, f.to)
	}
	in := &intro{from: &black, to: &black, left: fadeFull, speed: 4,
		pictures:  g.file(introPictures),
		animation: g.file(introAnimation)}
	in.makePalettes()
	g.setIntroMode()
	g.setStart(introAbove)
	g.introFrame(in)
	g.fillVideo(0x10000, 0x3F)
	g.attribute(0x11, 0x3F)
	g.drawAnimationPicture(in)
	g.c.ECX = 0x0F
	g.askMenuDriver(drvStart)
	g.askMenuDriver(drvPoll)

	skipped := false
	for !skipped && !in.done {
		g.introFrame(in)
		g.runEvents(in)
		skipped = g.introKey()
	}
	if !skipped {
		g.scrollText(in)
	}
	g.askMenuDriver(drvSilent)
	const menuMusic = 0x12
	g.c.SetBL(menuMusic)
	g.c.SetCL(0)
	g.askMenuDriver(drvPlay)
	for _, a := range [...]uint32{introAnimation, introPictures, scrollFile, groundFile, skyFile} {
		g.free(g.d16(a))
	}
}

// file is the contents of one that was loaded.
func (g *Game) file(selector uint32) []byte { return g.c.Mem[g.layer(selector):] }

func (g *Game) introKey() bool {
	const escape, space, keyboardPort = 0x01, 0x39, 0x60
	key := g.c.In(keyboardPort)
	return key == escape || key == space
}

const menuDriverName = 0x6360

// startMenuDriver loads the sound driver and the module of the intro or the
// menu (7082h, 7182h).
func (g *Game) startMenuDriver(module uint32) {
	g.loadDriver(menuDriverName, menuModule, menuDriver)
	g.c.SetES(g.c.DS)
	g.c.SetBL(0)
	g.c.EDX = module
	g.askMenuDriver(drvLoad)
}

// silentMenu does that after a table: the CD plays there.
func (g *Game) silentMenu() {
	const module = 0x80CA
	g.startMenuDriver(module)
	g.c.EBX = 0
	g.askMenuDriver(drvVolume)
}

// setIntroMode sets 320x200 dots with four planes, later 320x240 (698Ah).
func (g *Game) setIntroMode() {
	const mode13, pictureOff, pictureOn = 0x13, 0, 0x20
	g.c.SetAX(mode13)
	g.c.Int(0x10)
	g.c.Out(attributePort, pictureOff)
	g.c.Out(miscPort, 0xE3)
	g.unlock()
	g.registers(crtcPort, [][2]uint8{{0x06, 0x0E}, {0x07, 0x3E}, {0x09, 0x01}, {0x10, 0xC5}, {0x11, 0x2C},
		{0x12, 0x21}, {0x15, 0x9C}, {0x16, 0}, {0x14, 0}, {0x17, 0xE3}})
	g.register(sequencerPort, 4, 6)
	g.clearVideo(0x10000)
	g.c.In(statusPort)
	g.c.Out(attributePort, pictureOn)
	g.c.In(statusPort)
}

// The picture is 120 lines, each shown twice; or 240 lines; or 400.

func (g *Game) show120(in *intro) {
	g.setStart(0)
	g.introFrame(in)
	g.registers(crtcPort, [][2]uint8{{0x07, 0x3E}, {0x09, 0x41}, {0x12, 0x21}})
	g.setStart(0)
}

func (g *Game) show240(in *intro) {
	g.setStart(introAbove)
	g.introFrame(in)
	g.register(crtcPort, 0x09, 0x40)
}

func (g *Game) show400(in *intro) {
	g.setStart(introPicture)
	g.introFrame(in)
	g.registers(crtcPort, [][2]uint8{{0x09, 0x40}, {0x07, 0x3E}, {0x12, 0x8F}, {0x14, 0}, {0x16, 0}, {0x17, 0xE3},
		{0x0D, introPicture & 0xFF}, {0x0E, introPicture >> 8}}) // 0Eh is the cursor: meant was 0Ch
}

// introFrame does a step of fading and waits for the retrace (6E35h).
func (g *Game) introFrame(in *intro) {
	const (
		retrace = 0x6E26 // where the host takes over
		border  = 63     // a colour that stays black
	)
	g.askMenuDriver(drvPoll)
	if in.left <= 0 {
		g.c.Hook(retrace)
		return
	}
	in.left -= in.speed
	var now palette
	of := uint16(uint8(in.left))
	for i := range now {
		now[i] = uint8((uint16(in.from[i])*of + uint16(in.to[i])*(fadeFull-of)) >> 6)
	}
	clear(now[3*border:][:3])
	g.c.Hook(retrace)
	g.c.Out(colourPort, 0)
	for _, x := range now {
		g.c.Out(colourPort+1, x)
	}
}

func (in *intro) fade(from, to *palette, speed int8) {
	in.from, in.to, in.left, in.speed = from, to, fadeFull, speed
}

// fadeKept fades to a copy.
func (in *intro) fadeKept(from *palette, to []byte, speed int8) {
	copy(in.kept[:], to)
	in.fade(from, &in.kept, speed)
}

// picture gives one of the file.
func (in *intro) picture(number int) []byte {
	return in.pictures[binary.LittleEndian.Uint32(in.pictures[4*number:]):]
}

// makePalettes makes two for the animations: 32 colours, of 4 bits each, with
// and without what the two planes above them add (6FC0h).
func (in *intro) makePalettes() {
	colours := in.picture(animationPicture)
	put := func(p *palette, block int, add [3]uint8, half bool) {
		for i := range 32 {
			for j, x := range [...]uint8{colours[2*i], colours[2*i+1] >> 4, colours[2*i+1] & 15} {
				x = uint8(uint16(x) * 48 / 15)
				if half {
					x >>= 1
				}
				p[3*(64*block+i)+j] = x + add[j]
			}
		}
	}
	fill := func(p *palette, block int, colour [3]uint8) {
		for i := range 64 {
			copy(p[3*(64*block+i):], colour[:])
		}
	}
	put(&in.paper, 0, [3]uint8{}, false)
	fill(&in.paper, 1, [3]uint8{0x26, 0x20, 0x20})
	fill(&in.paper, 2, [3]uint8{0x3F, 0x3F, 0x3F})
	put(&in.paper, 3, [3]uint8{0x18, 0x12, 0x12}, true)
	for block := range 4 {
		put(&in.ink, block, [3]uint8{}, false)
	}
}

func (g *Game) drawAnimationPicture(in *intro) {
	const size, colours = 120 * introRow, 0x40
	dots := in.picture(animationPicture)[colours:]
	for plane := range uint32(4) {
		g.screen(plane)
		for i, dot := range dots[plane*size:][:size] {
			g.put(introAt+uint32(i), dot)
		}
	}
}

// Events of the intro, each at a time in ticks of the music.
const (
	introEvents    = 0x7ABC // time and routine
	introEventsEnd = 0x80BC
)

// runEvents runs those whose time has come. They may take some frames
// (7029h).
func (g *Game) runEvents(in *intro) {
	show := func(number, rows int, mode func(*intro)) { g.showPicture(in, number, rows, mode) }
	for {
		g.askMenuDriver(drvTicks)
		now := g.c.EAX
		at := introEvents + 8*uint32(in.event)
		if at >= introEventsEnd || now < g.d32(at) {
			return
		}
		switch g.d32(at + 4) {
		case 0x6BB1:
			g.animate120(in)
		case 0x6AC6:
			g.setStart(0)
			in.fadeKept(&black, in.paper[:], 4)
		case 0x6B62:
			in.fadeKept(&white, in.paper[:], 4)
			g.show120(in)
		case 0x6AF9, 0x6B1C:
			in.fade(&in.ink, &in.paper, 2)
		case 0x6B3F:
			in.fade(&in.paper, &in.ink, 2)
		case 0x6C1F:
			show(1, 240, g.show240)
		case 0x6C14:
			show(2, 240, g.show240)
		case 0x6C35:
			show(3, 400, g.show400)
		case 0x6C2A:
			show(4, 240, g.show240)
		case 0x6C40:
			show(5, 400, g.show400)
		case 0x6C4B:
			in.fade(&white, &white, 4)
			g.introFrame(in)
			g.askMenuDriver(drvPoll)
			show(7, 400, g.show400)
		case 0x6E1E:
			in.done = true
		}
		in.event++
	}
}

// showPicture draws one, a plane in a frame, and fades it in from white
// (6C82h, 6D50h).
func (g *Game) showPicture(in *intro, number, rows int, mode func(*intro)) {
	picture := in.picture(number)
	size := rows * introRow
	for plane := range 4 {
		g.screen(uint32(plane))
		for i, dot := range picture[fullPictures+plane*size:][:size] {
			g.put(introPicture+uint32(i), dot)
		}
		g.introFrame(in)
		g.askMenuDriver(drvPoll)
	}
	in.fadeKept(&white, picture[:fullPictures], 4)
	mode(in)
	g.askMenuDriver(drvPoll)
}

// flipMode has a write turn the chosen planes of one bit of the colours over.
func (g *Game) flipMode(bit uint8) {
	g.register(sequencerPort, 2, 0x0F)
	g.register(graphicsPort, 5, 0x42)
	g.register(graphicsPort, 8, bit)
	g.register(graphicsPort, 3, 0x18)
}

func (g *Game) flip(at uint32, planes uint8) {
	g.c.Video.Read(uint16(at))
	g.put(at, planes)
}

// animate120 draws the next picture of the animations: what changes in the
// two highest bits of the colours (6BB1h).
func (g *Game) animate120(in *intro) {
	const (
		skip = 0x10 // and more: bytes that stay, or 0 for a word with their number
		end  = 0xFF
	)
	for _, bit := range [...]uint8{0x40, 0x80} {
		g.flipMode(bit)
		at := uint32(introAt)
		for {
			b := in.animation[0]
			in.animation = in.animation[1:]
			if b == end {
				break
			}
			switch {
			case b < skip:
				g.flip(at, b)
				at++
			case b == skip:
				at += uint32(binary.LittleEndian.Uint16(in.animation))
				in.animation = in.animation[2:]
			default:
				at += uint32(b - skip)
			}
		}
	}
	g.register(graphicsPort, 5, 0x40)
	g.register(graphicsPort, 8, 0xFF)
	g.register(graphicsPort, 3, 0)
}

// scrollText shows the sky and the text over it.
func (g *Game) scrollText(in *intro) {
	const lines, last = 0x780, 0x21
	in.fadeKept(&white, g.skyColours(), 2)
	g.introFrame(in)
	g.show240(in)
	g.drawSky()
	text := g.file(scrollFile)
	for left := lines; left > last; {
		text = g.scrollLine(text)
		left--
		g.introFrame(in)
		if g.introKey() {
			break
		}
	}
	in.fade(in.to, &black, 2)
	for in.left > 0 {
		text = g.scrollLine(text)
		g.introFrame(in)
	}
}

// skyColours makes a palette of the sky's 16 colours: brighter where there is
// a cloud, and most where the text is too (7341h).
func (g *Game) skyColours() []byte {
	const none = 0xFF
	sky := g.file(skyFile)[:3*16]
	var p []byte
	for _, light := range [...]uint8{0, 0, 0, none, 0, 0, 0, 0, 0, 3, 10, 0, 25, 35, 45, 15} {
		for _, x := range sky {
			if light == none {
				x = 0
			} else {
				x = min(x+light, 0x3F)
			}
			p = append(p, x)
		}
	}
	return p
}

// drawSky draws it in four bits of the colours, and what is before it in the
// other four (72BBh).
func (g *Game) drawSky() {
	const size = 240 * introRow
	sky, ground := g.file(skyFile)[fullPictures:], g.file(groundFile)
	for plane := range uint32(4) {
		g.screen(plane)
		for i := plane * size; i < (plane+1)*size; i += 4 {
			dots := binary.LittleEndian.Uint32(sky[i:]) | binary.LittleEndian.Uint32(ground[i:])<<4
			for j := range uint32(4) {
				g.put(introPicture+i-plane*size+j, uint8(dots>>(8*j)))
			}
		}
	}
}

// scrollLine moves the text up by one line: each row of it says which bytes
// differ from the row above. It gives the text from the next row on (7230h).
func (g *Game) scrollLine(text []byte) (rest []byte) {
	const rows, end = 240, 0xFF
	g.flipMode(0x80)
	for y := range uint32(rows) {
		for text[0] != end {
			g.flip(introPicture+y*introRow+uint32(text[0]), text[1])
			text = text[2:]
		}
		text = text[1:]
		if y == 0 {
			rest = text
		}
	}
	return rest
}
