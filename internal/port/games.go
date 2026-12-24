package port

// The video games on the display.

const (
	keyLast  = 0xF1 // from vars: the key that went down last
	keyEnter = 0x1C

	gamePictures = 0xB195 // selector
	repeatFrames = 25     // before a held key counts again
)

// gamePicture finds the dots of a game's picture; the first is 1. These have
// no header.
func (g *Game) gamePicture(n uint32) []byte {
	file := g.layer(gamePictures)
	return g.c.Mem[file+g.c.R32(file+4*n):]
}

// putPicture draws one of w by h dots on the display. The original does not
// check the lines. Where it may be clear, dots of colour 0 are, and it may lie
// over the sides.
func (g *Game) putPicture(dots []byte, x, y, w, h int, clear bool) {
	to := g.c.Mem[g.layer(pictureLayer):]
	for row := range h {
		for col, dot := range dots[row*w : row*w+w] {
			if clear && (dot == 0 || x+col < 0 || x+col >= displayWidth) {
				continue
			}
			to[(y+row)*displayWidth+x+col] = dot + noDot
		}
	}
}

// held counts the frames until a held key works again, and tells whether it
// does now and is allowed to.
func (g *Game) held(key, wait uint32, may bool) bool {
	if g.d8(g.vars()+key) == 0 {
		g.p8(wait, 0)
		return false
	}
	n := g.d8(wait)
	if n == 0 && !may {
		return false
	}
	if n == 0 {
		g.p8(wait, repeatFrames)
	}
	g.p8(wait, g.d8(wait)-1)
	return n == 0
}

// choice is the game of table 2: the player picks one of three pieces of
// music, whose colours the table then has.
type choice struct {
	module
	a uint32 // for each player, the number; then:
}

const (
	choiceLeft  = 0x10 // frames until the key counts again
	choiceRight = 0x11
	choiceShown = 0x12 // the picture
	choiceTime  = 0x14 // and how long it still stays
	choiceSets  = 0x16 // three lists of colours
	choiceTexts = 0x22 // and names

	choices     = 3
	choiceTo    = 0x1A760 // from the module: where the colours go
	choiceMusic = 0x4CBE  // a script
)

func (c choice) mine() uint32 { return c.a + 2*uint32(c.d16(c.vars()+playerBit)) }
func (c choice) now() uint32  { return uint32(c.d16(c.mine())) }

func (c choice) reset() {
	const players = 8
	for i := range uint32(players) {
		c.p16(c.a+2*i, 0)
	}
	c.colours(0)
}

func (c choice) colours(n uint32) {
	const size = 36
	copy(c.mem[c.at(choiceTo):][:size], c.mem[c.d32(c.a+choiceSets+4*n):])
}

func (c choice) begin() {
	c.p16(c.mine(), 0)
	c.p8(c.a+choiceLeft, 0)
	c.p8(c.a+choiceRight, 0)
	c.p16(c.a+choiceShown, 0)
	c.p16(c.a+choiceTime, 6)
	c.p8(c.vars()+keyLast, 0)
}

func (c choice) step() bool {
	c.clearDisplay()
	shown := c.a + choiceShown
	c.putPicture(c.gamePicture(1+uint32(c.d16(shown))), 0, 0, displayWidth, 16, false)
	time := c.d16(c.a+choiceTime) - 1
	if int16(time) < 0 {
		time = 4
		c.p16(shown, (c.d16(shown)+1)%choices)
	}
	c.p16(c.a+choiceTime, time)

	n := c.now()
	if c.held(leftOn, c.a+choiceLeft, n > 0) {
		n--
	}
	if c.held(rightOn, c.a+choiceRight, n < choices-1) {
		n++
	}
	c.p16(c.mine(), uint16(n))
	c.print(c.d32(c.a + choiceTexts + 4*n))
	if key := c.vars() + keyLast; c.d8(key) == keyEnter {
		c.p8(key, 0)
		c.colours(n)
		c.show(c.at(choiceMusic))
		return true
	}
	return false
}

// shooting is the game of table 1: bad guys and others come up in four places,
// and the player shoots at one of them all the time.
type shooting struct {
	module
	a uint32
}

const (
	shotHits    = 0x00
	shotLives   = 0x02
	shotAim     = 0x04
	shotLeft    = 0x06 // frames until the key counts again
	shotRight   = 0x07
	shotEnough  = 0x08
	shotPoints  = 0x12 // the end of them
	shotPlaces  = 0x12 // four, of the size:
	placeSize   = 6
	placeTime   = 0 // that it stays as it is
	placePhase  = 2
	placeShows  = 4
	shotRandom  = 0x42 // the next of 256 times
	placesX     = 0x44
	aimsAt      = 0x4C
	shotPhases  = 0x54 // time and what it shows
	shotTimes   = 0x88
	shotForAll  = 0x2A0 // points, the end
	shotForOne  = 0x2A8
	phases      = 10
	places      = 4
	enough      = 25
	mostHits    = 30
	badGuy      = 2
	shoots      = 0x8000 // a phase in which one shoots at the player
	soundShoots = 0x11CA9
	soundHit    = 0x11CC3
	hitDigits   = 0x6061 // in the text of the script
	scriptAll   = 0x5FAE
	scriptMany  = 0x5F96
	scriptFew   = 0x5FA2
)

func (s shooting) begin() {
	s.clearDisplay()
	s.p8(s.a+shotEnough, 0)
	s.p16(s.a+shotHits, 0)
	s.p32(s.a+shotPoints-8, 0)
	s.p32(s.a+shotPoints-4, 0)
	s.p16(s.a+shotAim, 1)
	s.p16(s.a+shotLives, 4)
	s.p8(s.a+shotLeft, 0)
	s.p8(s.a+shotRight, 0)
	for i := range uint32(places) {
		s.empty(s.a + shotPlaces + i*placeSize)
	}
}

// empty makes a place empty for a while.
func (s shooting) empty(place uint32) {
	n := s.d16(s.a+shotRandom) & 0xFF
	s.p16(place+placeTime, s.d16(s.a+shotTimes+2*uint32(n)))
	s.p16(place+placePhase, 0)
	s.p16(place+placeShows, 0)
	s.p16(s.a+shotRandom, (n+1)&0xFF)
}

func (s shooting) step() bool {
	s.putPicture(s.gamePicture(1), 0, 0, displayWidth, 16, false)
	for i := range uint32(places) {
		s.place(i)
	}
	aim := s.a + shotAim
	at := s.d16(aim)
	switch v := s.vars(); {
	case s.d8(v+leftOn) != 0:
		if s.d8(s.a+shotLeft) == 0 {
			s.p8(s.a+shotRight, 0)
		}
		if s.held(leftOn, s.a+shotLeft, at != 0) {
			s.p16(aim, at-1)
		}
	case s.d8(v+rightOn) != 0:
		if s.d8(s.a+shotRight) == 0 {
			s.p8(s.a+shotLeft, 0)
		}
		if s.held(rightOn, s.a+shotRight, at != places-1) {
			s.p16(aim, at+1)
		}
	default:
		s.p8(s.a+shotLeft, 0)
		s.p8(s.a+shotRight, 0)
	}
	to := int(s.d16(s.a+aimsAt+2*uint32(s.d16(aim))) / 2) // in dots, line by line
	s.putPicture(s.gamePicture(14), to%displayWidth, to/displayWidth, 16, 15, true)

	hits := s.d16(s.a + shotHits)
	if s.s16(s.a+shotLives) <= 0 {
		s.p8(s.at(hitDigits), '0')
		s.p8(s.at(hitDigits+1), '0')
		s.number(s.at(hitDigits+2), hits)
		if s.d8(s.a+shotEnough) != 0 {
			s.show(s.at(scriptMany))
		} else {
			s.show(s.at(scriptFew))
		}
		return true
	}
	if hits < mostHits {
		return false
	}
	s.addDecimal(s.a+shotPoints, s.a+shotForAll)
	s.addDecimal(s.record()+8, s.a+shotPoints)
	s.show(s.at(scriptAll))
	return true
}

// place moves and draws one.
func (s shooting) place(i uint32) {
	a := s.a + shotPlaces + i*placeSize
	if n := s.d16(a + placeTime); n != 0 {
		s.p16(a+placeTime, n-1)
	} else if phase := s.d16(a+placePhase) + 1; phase >= phases {
		s.empty(a)
	} else {
		s.p16(a+placePhase, phase)
		at := s.a + shotPhases + 4*uint32(phase)
		shows := s.d16(at + 2)
		s.p16(a+placeTime, s.d16(at))
		if shows&shoots != 0 {
			shows &^= shoots
			s.p16(s.a+shotLives, s.d16(s.a+shotLives)-1)
			s.effect(s.at(soundShoots))
		}
		s.p16(a+placeShows, shows)
	}
	shows := s.d16(a + placeShows)
	if shows == 0 {
		return
	}
	if shows == badGuy && uint32(s.d16(s.a+shotAim)) == i {
		hits := s.d16(s.a+shotHits) + 1
		s.p16(s.a+shotHits, hits)
		if hits == enough {
			s.p8(s.a+shotEnough, 0xFF)
		}
		s.effect(s.at(soundHit))
		s.addDecimal(s.a+shotPoints, s.a+shotForOne)
		s.empty(a)
		return
	}
	picture := 1 + 3*i + uint32(shows)
	if picture >= 14 {
		picture = 2
	}
	x := s.d16(s.a + placesX + 2*i)
	s.putPicture(s.gamePicture(picture), int(x), 0, 32, 16, false)
}
