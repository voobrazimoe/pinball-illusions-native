package port

// A script's record: the position in it, then the commands. Each is a number
// and its arguments; 0 ends the script.
const (
	scriptAt   = 0x02
	scriptCode = 0x04
)

// Variables of the scripts, from vars.
const (
	scriptNow = 0x2A22 // the one that runs, or 0

	modeRuns  = 0xD4F
	modeWaits = 0xD50
	modeEnds  = 0xD51
	modeTime  = 0xD62 // frames left of a wait, or negative
	modeGoal  = 0xD66 // that ends the wait
	modeLate  = 0xD6A // where to go on after the time,
	modeOver  = 0xD6C // or when the balls are lost
	loopCount = 0xD6E

	ballsToCome  = 0xD3A // extra balls that are not launched yet
	multiball    = 0xD2E
	saveTime     = 0xD3E
	clockSeconds = 0x2A6E // of the wait, for the display

	newsNow    = 0x2A58 // what the display shows while nothing else
	newsLayout = 0x2A5C
	displayNow = 0x2A2E
	displayAll = 0x2A2A // a ring as showList
	displayAt  = 0x2A28

	gameNow    = 0x2A70 // a video game: its first and its next part
	gameRuns   = 0x2A74
	gameOver   = 0x2A7F
	gameHelp   = 0x2CD10 // the routines of the program that it uses
	holeEvents = 0x2A64  // the top of the stack of holes that changed

	holeFlags  = 0x00 // bit 1: shut
	holeTarget = 0x34

	waitState = 0xE44
)

// scripts runs a command of the script that is next (2D080h).
func (g *Game) scripts() {
	v := g.vars()
	s := g.d32(v + scriptNow)
	if s == 0 {
		n := g.d16(v + showNow)
		at := index(g.d32(v+showList), int(int16(n)), 4)
		if s = g.d32(at); s == 0 {
			return
		}
		g.p32(at, 0)
		g.p16(v+showNow, (n+1)&63)
		g.p32(v+scriptNow, s)
		g.p16(s+scriptAt, 0)
	}
	if !g.command(s) {
		g.p32(v+scriptNow, 0)
	}
}

// mode goes on with the script of the mode that runs (2CD3Ch).
func (g *Game) mode() {
	v := g.vars()
	if g.d8(v+gameRuns) != 0 {
		g.videoGame()
		return
	}
	if g.d8(v+multiball) != 0 && g.d16(v+ballsToCome)+g.d16(v+ballCount) <= 1 {
		g.p8(v+multiball, 0)
		g.p8(v+modeEnds, 0xFF)
	}
	s := g.d32(v + modeScript)
	if g.d8(v+modeWaits) != 0 {
		to := uint32(0)
		left := g.s16(v + modeTime)
		switch over := g.d16(v + modeOver); {
		case g.d8(v+modeEnds) != 0 && over != 0:
			to = modeOver
		case g.d8(v+modeEnds) != 0 || left == 0:
			to = modeLate
		default:
			if left > 0 {
				left--
				g.p16(v+modeTime, uint16(left))
				seconds := uint16(left) / g.d16(v+secondTicks)
				g.p8(v+clockSeconds, uint8(seconds>>8))
				g.p8(v+clockSeconds+1, uint8(seconds))
			}
			goal := g.d32(v + modeGoal)
			if goal == 0 || g.d8(goal+goalOpen)&g.playerMask() != 0 {
				return
			}
		}
		if to != 0 && s != 0 {
			g.p16(s+scriptAt, g.d16(v+to))
			g.p16(v+to, 0)
		}
	}
	if s != 0 {
		g.p8(v+modeWaits, 0)
		g.p32(v+modeGoal, 0)
		if g.command(s) {
			return
		}
		g.p32(v+modeScript, 0)
		g.p32(v+newsLayout, 0)
		g.p32(v+newsNow, 0)
	}
	g.p32(v+modeGoal, 0)
	g.p16(v+modeTime, 0)
	g.p16(v+modeLate, 0)
	g.p8(v+modeWaits, 0)
	g.p8(v+modeRuns, 0)
	g.p8(v+modeEnds, 0)
}

// videoGame runs one on the display once that shows nothing else.
func (g *Game) videoGame() {
	v := g.vars()
	next := func(list, at uint32) uint32 { return g.d32(index(g.d32(v+list), int(g.s16(v+at)), 4)) }
	g.p8(v+gameOver, 0)
	if g.d32(v+scriptNow) != 0 || next(showList, showNow) != 0 ||
		g.d32(v+displayNow) != 0 || next(displayAll, displayAt) != 0 {
		return
	}
	game := g.d32(v + gameNow)
	g.p32(regA0, game)
	g.p32(regBall, gameHelp)
	g.original(g.d32(game + 4))
	if g.c.ZF { // it goes on
		return
	}
	g.p8(v+gameOver, 0xFF)
	g.p8(v+gameRuns, 0)
	g.p32(v+gameNow, 0)
}

// The commands.
const (
	cmdOpen        = 1 + iota // a goal until it is reached
	cmdOpenFor                // some seconds
	cmdFinish                 // a goal cannot be reached any more
	cmdRaiseTarget            // a drop target
	cmdReach                  // a goal
	cmdResetAmount
	cmdSetAmount
	cmdOpenHole
	cmdMode
	cmdJump
	cmdSaveBall // for some seconds
	cmdReopen
	cmdResetCounter
	cmdClose
	cmdStartSlide
	cmdStopSlide
	cmdNews
	cmdSetMore
	cmdMusic
	cmdVideoGame
	cmdSetCount
	cmdRestartCount
	cmdUnless // a goal is open
	cmdShutHole
	cmdQuiet
	cmdFreeBall
	cmdBalls
	cmdWait
	cmdLoop
	cmdOnLost
	cmdLoopCount
)

// commandSize is how far each is from the next.
var commandSize = [...]uint16{0, 6, 8, 6, 8, 6, 6, 14, 6, 6, 4, 4, 6, 6, 6, 6, 6, 6, 14, 6, 6, 8, 6, 8, 10,
	2, 6, 4, 10, 4, 4, 4}

// command runs the next command of a script, unless that is over. Then the
// script starts from the beginning the next time.
func (g *Game) command(s uint32) bool {
	v, mask := g.vars(), g.playerMask()
	pos := g.d16(s + scriptAt)
	at := index(s+scriptCode, int(int16(pos)), 1)
	c := g.d16(at)
	if c == 0 {
		g.p16(s+scriptAt, 0)
		return false
	}
	g.p16(s+scriptAt, pos+commandSize[c])
	word, a := g.d16(at+2), g.d32(at+2)
	switch c {
	case cmdOpen:
		was := g.d8(a+goalOpen) & mask
		g.set(a+goalOpen, mask)
		if was == 0 && g.d8(a+goalDone)&mask == 0 {
			g.announce(a)
		}
		g.open(a, forever)
	case cmdOpenFor:
		if g.d8(a+goalDone)&mask == 0 {
			g.set(a+goalOpen, mask)
			g.announce(a)
			g.open(a, g.frames(g.d16(at+6)))
		}
	case cmdFinish:
		g.darkenGoal(a)
		g.set(a+goalDone, mask)
		if g.s16(a+goalTime) >= 0 && g.d8(a)&staysLit == 0 {
			g.off(a+goalOpen, mask)
		}
		g.p16(a+goalTime, forever)
	case cmdRaiseTarget:
		if g.d16(a) == triggerDrop {
			g.p8(a+dropDown, 0)
			g.p32(regA0, a)
			g.p16(regD0, g.d16(at+6))
			g.original(0x28E5D)
		}
	case cmdReach:
		g.reach(a)
	case cmdResetAmount:
		g.resetAmount(a)
	case cmdSetAmount:
		g.p32(a+counterSum, g.d32(at+6))
		g.p32(a+counterSum+4, g.d32(at+10))
	case cmdOpenHole:
		g.holeEvent(a, 0, 0)
	case cmdMode:
		g.startMode(a)
	case cmdJump:
		g.p16(s+scriptAt, word)
	case cmdSaveBall:
		g.p16(v+saveTime, g.frames(word))
	case cmdReopen:
		g.off(a+goalDone, mask)
	case cmdResetCounter:
		g.resetCounter(a)
		for step := a + counterSteps; g.s16(step) >= 0; step += stepSize {
			g.off(step+stepDone, mask)
			if lamp := g.d32(step + stepLamp); lamp != 0 {
				g.darken(lamp)
			}
		}
	case cmdClose:
		if g.d8(a)&staysLit == 0 {
			g.off(a+goalOpen, mask)
			g.darkenGoal(a)
		}
	case cmdStartSlide:
		const start = 0x0A
		g.p32(a+slideValue, g.d32(a+start))
		g.p32(a+slideValue+4, g.d32(a+start+4))
		g.p8(a+slideMoves, 0xFF)
	case cmdStopSlide:
		g.p8(a+slideMoves, 0)
	case cmdNews:
		g.showNews(a)
	case cmdSetMore:
		g.p32(a+counterMore, g.d32(at+6))
		g.p32(a+counterMore+4, g.d32(at+10))
	case cmdMusic:
		g.p32(regA0, a)
		g.original(0x2F85C)
	case cmdVideoGame:
		g.p32(v+gameNow, a)
		g.p8(v+gameRuns, 0xFF)
		g.p32(regA0, a)
		g.p32(regBall, gameHelp)
		g.original(g.d32(a))
	case cmdSetCount:
		g.setCount(a, g.d16(at+6))
	case cmdRestartCount:
		g.setCount(a, g.d16(a+counterStart))
	case cmdUnless:
		if g.d8(a+goalDone)&mask != 0 || g.d8(a+goalOpen)&mask == 0 {
			g.p16(s+scriptAt, g.d16(at+6))
		}
	case cmdShutHole:
		g.holeEvent(a, 2, g.d32(at+6))
	case cmdQuiet:
		if g.d16(v+waitState) == 5 {
			g.original(0xB927)
		}
	case cmdFreeBall:
		g.freeBall(a)
	case cmdBalls:
		g.addBalls(word)
	case cmdWait:
		if a != 0 && g.d8(a+goalOpen)&mask == 0 {
			a = 0
		}
		g.p32(v+modeGoal, a)
		if t := g.s16(at + 6); t > 0 {
			g.p16(v+modeTime, g.frames(uint16(t)))
		} else if t < 0 {
			g.p16(v+modeTime, uint16(t))
		}
		g.p16(v+modeLate, g.d16(at+8))
		g.p8(v+modeWaits, 0xFF)
	case cmdLoop:
		if n := g.d16(v + loopCount); n != 0 {
			g.p16(v+loopCount, n-1)
			g.p16(s+scriptAt, word)
		}
	case cmdOnLost:
		g.p16(v+modeOver, word)
	case cmdLoopCount:
		g.p16(v+loopCount, word)
	}
	return true
}

// startMode starts the script of a mode, unless one runs. The goals that do
// not count then lose their lamps (2DA7Bh).
func (g *Game) startMode(s uint32) {
	v := g.vars()
	if g.d8(v+modeRuns) != 0 {
		return
	}
	g.p16(v+modeOver, 0)
	g.p8(v+multiball, 0)
	g.p16(s+scriptAt, 0)
	g.p32(v+modeScript, s)
	g.p16(v+modeTime, 0)
	g.p32(v+modeGoal, 0)
	g.p16(v+loopCount, 0)
	g.p8(v+modeWaits, 0)
	g.p8(v+modeRuns, 0xFF)
	g.p8(v+modeEnds, 0)
	g.p32(v+newsLayout, 0)
	g.p32(v+newsNow, 0)
	for goal := g.d32(v + openHead); goal != 0; goal = g.d32(goal + goalNext) {
		if lamp := g.d32(goal + goalLamp); g.d8(goal)&notInModes != 0 && lamp != 0 {
			g.off(lamp+lampOn, g.playerMask())
		}
	}
}

// holeEvent opens or shuts a hole, which something else does from the stack.
func (g *Game) holeEvent(hole uint32, shut uint8, target uint32) {
	v := g.vars()
	g.p8(hole+holeFlags, g.d8(hole+holeFlags)&^2|shut)
	g.p32(hole+holeTarget, target)
	top := g.d32(v+holeEvents) - 4
	g.p32(top, hole)
	g.p32(v+holeEvents, top)
}

// freeBall takes the ball in a hole back to the plunger (2D60Ah).
func (g *Game) freeBall(hole uint32) {
	v := g.vars()
	g.off(hole+holeFlags, 2)
	g.p32(hole+holeTarget, 0)
	b := ball{g, g.d32(index(v+ballByID, int(g.d8(hole+holeBall)), 4))}
	g.p32(regBall, b.a)
	b.p8(ballStuck, b.d8(ballStuck)&^0x80)
	g.p8(hole+holeBall, 0)
	g.original(0x14DD6)
	g.p16(v+ballCount, g.d16(v+ballCount)-1)
	g.toPlunger(ball{g, g.d32(regBall)})
	g.p16(v+ballsToCome, g.d16(v+ballsToCome)+1)
}

// addBalls has more balls launched until there are so many (2D70Eh).
func (g *Game) addBalls(want uint16) {
	const most = 13
	v := g.vars()
	if want <= most {
		for {
			n := g.d16(v+ballCount) + g.d16(v+ballsToCome)
			if n >= want {
				break
			}
			g.p16(v+ballsToCome, g.d16(v+ballsToCome)+1)
			b := ball{g, g.d32(index(v+ballList, int(n), 4))}
			g.p32(regBall, b.a)
			b.p8(ballGone, 0)
			b.p8(ballNew, 0xFF)
		}
	}
	g.p8(v+multiball, 0xFF)
}

const (
	ballByID     = 0x1076 // the balls by their numbers, from 1
	plungerLane  = 0x2906 // starts with the number of the ball at the plunger
	launchKey    = 0xE62
	launchSpeed  = 0x1770
	launchEffect = 0x1009A
)

// launch sends the ball at the plunger off, when the player wants it or, with
// more balls to come, at once (2F2AFh).
func (g *Game) launch() {
	v := g.vars()
	if g.d8(v+relaunched) == 0 {
		if g.d16(v+ballsToCome) != 0 && g.d8(v+launched) == 0 {
			g.p16(v+ballCount, g.d16(v+ballCount)+1)
			g.p16(v+ballsToCome, g.d16(v+ballsToCome)-1)
			g.p8(v+relaunched, 0xFF)
			g.p8(v+launched, 0xFF)
			g.sound(launchEffect)
			return
		}
		if g.d8(v+launchKey) == 0 {
			return
		}
		g.p8(v+launchKey, 0)
	}
	lane := g.d32(v + plungerLane)
	id := g.d8(lane)
	if id == 0 {
		return
	}
	g.p8(lane, 0)
	b := ball{g, g.d32(index(v+ballByID, int(id), 4))}
	b.p16(ballSpeedY, b.s16(ballSpeedY)-launchSpeed)
}
