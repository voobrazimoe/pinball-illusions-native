package port

// Variables of the display, from vars.
const (
	displayIn     = 0x2A26 // where the next program goes in displayAll
	priority      = 0x2A3A // two bytes, of what is on
	waiting       = 0x2A3C // for an animation or the time below
	waitFrames    = 0x2A3E
	displayDelay  = 0x2A40
	loopsLeft     = 0x2A4E
	animations    = 0x2A50 // the first of a list,
	lastAnimation = 0x2A54 // and the last
	background    = 0x2A58 // the program to run when there is no other,
	backAnimation = 0x2A5C // and its animation
	countAmount   = 0x2A70 // the end of a number of the table's
	displayBusy   = 0x2A74 // with something that is no program
	perSecond     = 0x50

	displayRing = 0xF71C  // variable of the program: the memory of displayAll
	blinkPhase  = 0x0BAD4 // changes every frame
)

// A program for the display is a header and commands, each a word and its
// arguments. A frame runs one of them; the background's run all at once.
const (
	programFlags    = 0 // 1 for a background
	programPriority = 2 // two bytes
	programAt       = 4
	programCode     = 6
)

// The commands, with 0 for the end.
const (
	putAnimation    = 1 + iota
	putNothing      // clears both layers
	putText         //
	_               //
	putCount        // a number at an address
	putDecimal      //
	putFor          // waits for some seconds, or for the animations
	putScore        //
	putPlayersCount // one of a list with a number for each player
	putDelay        // waits before the next command
	putRoutine      // runs a routine of the table
	putBackground   // starts the background's animation
	putNoTexts      //
	putAmount       // countAmount
	putNoPictures   //
	putEffect       // plays a sound or music
	_               //
	putBonus        //
	putLoops        // sets how often to loop,
	putLoop         // and loops
	_               //
	_               //
	_               //
	putOtherColours //
	putColours      //
	putBlinking     // a text, in some of the frames
)

var commandSizes = [...]uint16{putAnimation: 16, putNothing: 2, putText: 6, 4: 6, putCount: 14,
	putDecimal: 14, putFor: 4, putScore: 10, putPlayersCount: 14, putDelay: 4, putRoutine: 6,
	putBackground: 16, putNoTexts: 2, putAmount: 10, putNoPictures: 2, putEffect: 6, 17: 2,
	putBonus: 10, putLoops: 4, putLoop: 4, 21: 6, 22: 6, 23: 6, putOtherColours: 2,
	putColours: 2, putBlinking: 8}

// runDisplay goes on with the display's program (2F35Ch).
func (g *Game) runDisplay() {
	v := g.vars()
	if n := g.d16(v + displayDelay); n != 0 {
		g.p16(v+displayDelay, n-1)
		g.p8(scoreMade, 0xFF)
		return
	}
	if g.d8(v+waiting) != 0 {
		if g.d32(v+animations) != 0 {
			return
		}
		if n := g.d16(v + waitFrames); n != 0 {
			g.p16(v+waitFrames, n-1)
			g.p8(scoreMade, 0xFF)
			return
		}
		g.p8(v+waiting, 0)
	}
	program := g.d32(v + displayNow)
	if program == 0 {
		next := index(g.d32(v+displayAll), int(g.s16(v+displayAt)), 4)
		if program = g.d32(next); program == 0 {
			g.idleDisplay()
			return
		}
		g.p32(next, 0)
		g.p16(v+displayAt, (g.d16(v+displayAt)+1)&63)
		g.p32(v+displayNow, program)
		g.p16(program+programAt, 0)
		g.clearDisplay()
	}
	if !g.displayStep(program) {
		g.endProgram()
		g.clearDisplay()
	}
	g.p8(scoreMade, 0xFF)
}

// endProgram forgets the one that runs.
func (g *Game) endProgram() {
	v := g.vars()
	g.p32(v+displayNow, 0)
	g.p16(v+displayDelay, 0)
	g.p16(v+waitFrames, 0)
	g.p32(v+animations, 0)
}

// idleDisplay shows the background, or the score.
func (g *Game) idleDisplay() {
	v := g.vars()
	g.p16(v+priority, 0)
	if g.d32(v+animations) != 0 {
		return
	}
	if program := g.d32(v + background); program != 0 {
		for g.displayStep(program) {
		}
		g.p8(scoreMade, 0xFF)
		return
	}
	if g.d16(v+gameState) != stateAttract && g.d8(v+displayBusy) == 0 && g.d8(scoreMade) == 0xFF {
		g.p8(scoreMade, 0)
		g.clearDisplay()
		g.writeScore()
	}
}

// displayStep runs a program's next command, or rewinds it at its end and
// returns false.
func (g *Game) displayStep(program uint32) bool {
	v := g.vars()
	at := program + programCode + uint32(int32(g.s16(program+programAt)))
	command := g.d16(at)
	if command == 0 {
		g.p16(program+programAt, 0)
		return false
	}
	g.p16(program+programAt, g.d16(program+programAt)+commandSizes[command])
	word, address := g.d16(at+2), g.d32(at+2)
	switch command {
	case putAnimation:
		g.p32(v+animations, address)
		g.startAnimation(address, at+6)
		g.p16(address+animRepeats, g.d16(at+14))
	case putBackground:
		if address != g.d32(v+backAnimation) {
			g.p32(v+backAnimation, address)
			g.startAnimation(address, at+6)
		}
	case putNothing:
		g.clearDisplay()
	case putNoTexts:
		g.clearTexts()
	case putNoPictures:
		g.clearPictures()
	case putText:
		g.print(address)
	case putBlinking:
		if g.d16(at+6)&g.d16(blinkPhase) != 0 {
			g.print(address)
		}
	case putCount:
		g.writeCount(g.style(at+6), g.big16(address-2))
	case putPlayersCount:
		g.writeCount(g.style(at+6), g.d16(index(address, int(g.s16(v+playerBit)), 2)-2))
	case putAmount:
		g.writeCount(g.style(at+2), g.big16(v+countAmount-2))
	case putDecimal:
		g.writeDecimal(g.style(at+6), address)
	case putScore:
		g.writeDecimal(g.scoreStyle(g.style(at+2)), g.record()+8)
	case putBonus:
		g.writeDecimal(g.style(at+2), g.record()+16)
	case putFor:
		g.p16(v+waitFrames, word*g.d16(v+perSecond))
		g.p8(v+waiting, 0xFF)
	case putDelay:
		g.p16(v+displayDelay, word)
	case putRoutine:
		g.p32(regA0, address)
		g.p32(regA1, at)
		g.p16(regD6, g.d16(v+playerBit))
		g.p16(regD7, g.d16(v+playerMask))
		g.original(address)
	case putEffect:
		g.effect(address)
	case putLoops:
		g.p16(v+loopsLeft, word)
	case putLoop:
		n := g.d16(v+loopsLeft) - 1
		g.p16(v+loopsLeft, n)
		if n != 0 {
			g.p16(program+programAt, word)
		}
	case putOtherColours:
		g.displayColours(0xBA8F)
	case putColours:
		g.displayColours(0xBA83)
	}
	return true
}

// displayColours gives the pictures their four colours (0BA9Bh, 0BAB6h).
func (g *Game) displayColours(from uint32) {
	const dacIndex, dacData = 0x3C8, 0x3C9
	g.c.Out(dacIndex, noDot)
	for i := range uint32(4 * 3) {
		g.c.Out(dacData, g.d8(from+i)>>2)
	}
}

// showNews gives the display a program: a background, or one that takes the
// place of others that matter less and waits for those that matter as much
// (2FEDBh).
func (g *Game) showNews(program uint32) {
	v := g.vars()
	if program == 0 {
		return
	}
	if g.d16(program+programFlags)&1 != 0 {
		if g.d32(v+displayNow) == 0 {
			g.clearDisplay()
		}
		g.p32(v+background, program)
		g.p32(v+backAnimation, 0)
		return
	}
	first, second := g.d8(program+programPriority), g.d8(program+programPriority+1)
	onFirst, onSecond := g.d8(v+priority), g.d8(v+priority+1)
	switch same := first == onFirst; {
	case first > 0x7F, first > onFirst, same && second == onSecond:
		g.p32(v+displayAll, displayRing)
		g.p32(displayRing, 0)
		g.p16(v+displayIn, 0)
		g.p16(v+displayAt, 0)
		g.clearDisplay()
		g.displayColours(0xBA83)
		g.p8(v+waiting, 0)
		g.endProgram()
	case first < onFirst, second < onSecond:
		return
	}
	n := g.d16(v + displayIn)
	at := index(g.d32(v+displayAll), int(int16(n)), 4)
	g.p32(at, program)
	g.p32(at+4, 0)
	g.p16(v+displayIn, (n+1)&63)
	g.p8(v+priority, first)
	g.p8(v+priority+1, second)
}

// An animation.
const (
	animNext    = 0x00
	animX       = 0x06 // in bytes of the Amiga's screen, 8 of its dots each
	animRepeats = 0x0E
	animWait    = 0x10 // frames to the next picture,
	animSpeed   = 0x11 // and between pictures
	animLeft    = 0x12 // pictures
	animAt      = 0x16 // where the next one is in the file, 0 at the start
	animWidth   = 0x1A
	animHeight  = 0x1E
	animCount   = 0x22 // of pictures
	animNumber  = 0x24 // in the file

	animFile = 0x278D2 // selector
)

// startAnimation rewinds one and places it: x, which must be a multiple of 16
// dots of the Amiga's screen, and three numbers that are not used.
func (g *Game) startAnimation(a, place uint32) {
	g.p16(a+animX, g.d16(place)>>4*2)
	for i := uint32(2); i < 8; i += 2 {
		g.p16(a+animX+i, g.d16(place+i))
	}
	g.p8(a+animWait, 0)
	g.rewind(a)
}

func (g *Game) rewind(a uint32) {
	g.p16(a+animLeft, g.d16(a+animCount))
	g.p32(a+animAt, 0)
}

// animate shows the next pictures of the animations, or of the background's
// when there are none (27A0Eh).
func (g *Game) animate() {
	v := g.vars()
	back := g.d32(v + backAnimation)
	a := g.d32(v + animations)
	if a == 0 {
		if back == 0 { // the original rewinds what is at address 0
			g.p16(regBall+2, 0)
			return
		}
		if g.d16(v+displayNow) != 0 {
			g.rewind(back)
		} else if g.nextPicture(back) && g.lastPicture(back) {
			g.rewind(back)
		}
		return
	}
	if back != 0 {
		g.rewind(back)
	}
	for before := uint32(0); a != 0; {
		if !g.nextPicture(a) {
			return
		}
		if g.lastPicture(a) {
			if n := g.d16(a + animRepeats); n != 0 {
				g.p16(a+animRepeats, n-1)
				g.rewind(a)
			} else {
				next := g.d32(a + animNext)
				if before != 0 {
					g.p32(before+animNext, next)
				} else {
					g.p32(v+animations, next)
				}
				if next == 0 {
					g.p32(v+lastAnimation, before)
				}
				g.p32(a+animNext, 0)
			}
		}
		before, a = a, g.d32(a+animNext)
	}
}

// lastPicture counts a picture and tells whether it was the last.
func (g *Game) lastPicture(a uint32) bool {
	n := g.d16(a+animLeft) - 1
	g.p16(a+animLeft, n)
	return n == 0
}

// nextPicture puts an animation's next one into the picture layer, unless it
// is too early (27C2Ah). In the file it is a stream of dots 0 to 4 and, above
// that, numbers of dots to leave as they are.
func (g *Game) nextPicture(a uint32) bool {
	const mostDots = 4
	if n := g.d8(a + animWait); n != 0 {
		g.p8(a+animWait, n-1)
		return false
	}
	g.p8(a+animWait, g.d8(a+animSpeed))

	mem, file := g.c.Mem, g.layer(animFile)
	at := g.d32(a + animAt)
	if at == 0 {
		n := g.d32(a + animNumber)
		if n >= g.c.R32(file) {
			n = 1
		}
		at = g.c.R32(file + 4*n)
		g.p32(a+animWidth, uint32(g.c.R16(file+at)))
		g.p32(a+animHeight, uint32(g.c.R16(file+at+2)))
		g.p16(a+animCount, g.c.R16(file+at+4))
		g.p16(a+animLeft, g.c.R16(file+at+4))
		at += 6
	}
	to := g.layer(pictureLayer) + 4*uint32(g.d16(a+animX))
	width := g.d32(a + animWidth)
	for range g.d32(a + animHeight) {
		for x := uint32(0); x < width; at++ {
			if v := mem[file+at]; v > mostDots {
				x += uint32(v - mostDots)
			} else {
				mem[to+x] = noDot + v
				x++
			}
		}
		to += displayWidth
	}
	g.p32(a+animAt, at)
	return true
}

// Variables of the music, from vars. The record of a piece says where in the
// table's module it is, and its track on the CD.
const (
	musicLevel    = 0x59 // of what plays, and of the lasting piece
	musicTrack    = 0x2A80
	musicStart    = 0x2A84 // above 0 for a jingle, below for what lasts
	musicPosition = 0x2A88
	musicRow      = 0x2A8A
)

// music asks for a piece (2F85Ch). To one that lasts the game comes back after
// jingles.
func (g *Game) music(record uint32) {
	v := g.vars()
	level := g.d8(record + 10)
	if g.d8(overlay) == 0 {
		g.p16(v+musicTrack, g.d16(record+8))
		g.p8(v+musicLevel, level)
	} else {
		g.p8(v+musicLevel, level|2)
	}
	if g.s16(record+2) < 0 {
		g.p8(v+musicLevel+1, g.d8(v+musicLevel))
		g.p16(v+musicTrack+2, g.d16(v+musicTrack))
	}
	g.p16(v+musicPosition, g.d16(record+4))
	g.p16(v+musicRow, g.d16(record+6))
	g.p16(v+musicStart, g.d16(record+2))
}

// showLayers copies the display to the screen, on every second row (27D0Ah).
func (g *Game) showLayers() {
	const (
		screenAt = 0xB922 // a variable of the program
		rows     = 16
	)
	text, picture := g.c.Mem[g.layer(textLayer):], g.c.Mem[g.layer(pictureLayer):]
	at := g.d32(screenAt)
	for odd := range uint32(2) {
		g.screen(2 * odd)
		for y := range uint32(rows) {
			for x := range uint32(displayWidth / 2) {
				from := y*displayWidth + 2*x + odd
				g.put(at+y*2*tableRow+x, text[from]|picture[from])
			}
		}
	}
}

// keepDisplay puts the display aside for a pause, and restoreDisplay brings it
// back (28388h, 283A3h).
func (g *Game) keepDisplay() {
	g.copyLayer(pictureLayer, pictureKept)
	g.copyLayer(textLayer, textKept)
}

func (g *Game) restoreDisplay() {
	g.copyLayer(pictureKept, pictureLayer)
	g.copyLayer(textKept, textLayer)
}

const (
	textKept    = 0x27D04 // selectors
	pictureKept = 0x27D06
)

func (g *Game) copyLayer(from, to uint32) {
	const size = displayWidth * displayRows
	copy(g.c.Mem[g.layer(to):][:size], g.c.Mem[g.layer(from):])
}

// displayRoutines are those of this file, as the original's code calls them.
func (g *Game) displayRoutines() []Routine {
	return []Routine{
		{Addr: 0x0BA9B, Name: "colours", Run: func() { g.displayColours(0xBA83) }},
		{Addr: 0x0BAB6, Name: "other colours", Run: func() { g.displayColours(0xBA8F) }},
		{Addr: 0x27D0A, Name: "showLayers", Run: g.showLayers},
		{Addr: 0x28388, Name: "keepDisplay", Run: g.keepDisplay},
		{Addr: 0x283A3, Name: "restoreDisplay", Run: g.restoreDisplay},
		{Addr: 0x27A0E, Name: "animate", Run: g.animate},
		{Addr: 0x2F35C, Name: "runDisplay", Run: g.runDisplay},
		{Addr: 0x2F85C, Name: "music", Run: func() { g.music(g.d32(regA0)) }},
		{Addr: 0x2FEDB, Name: "showNews", Run: func() { g.showNews(g.d32(regA0)) }},
	}
}
