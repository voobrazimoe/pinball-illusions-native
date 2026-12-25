package port

// A goal's record: something to hit while it is open.
const (
	goalFlags  = 0x00
	goalOpen   = 0x01 // a bit for each player
	goalDone   = 0x02 // too
	goalLamp   = 0x04
	goalOther  = 0x08 // a lamp that it lights
	goalOpened = 0x0C // the effect and what the display shows when it opens,
	goalEffect = 0x10 // and the same when it is reached
	goalNews   = 0x14
	goalText   = 0x18
	goalPoints = 0x2C // the end of them
	goalKind   = 0x2C
	goalTime   = 0x2E // frames until it closes, or negative
	goalNext   = 0x30 // of the open ones
	goalArg    = 0x34 // what these are depends on the kind
	goalArg2   = 0x38
	goalAmount = 0x40 // the end of an amount

	staysOpen   = 0x0A // flags: it can be reached again,
	staysLit    = 0x02
	goalListed  = 0x04 // it is in the list,
	notInModes  = 0x10 // its lamp is off during a mode
	forever     = 0xFFFF
	openHead    = 0x2A32
	openTail    = 0x2A36
	modeScript  = 0xD5E // the script of the mode that runs, or 0
	secondTicks = 0x50  // frames in a second
)

// frames is how many frames some seconds are.
func (g *Game) frames(seconds uint16) uint16 { return seconds * g.d16(g.vars()+secondTicks) }

func (g *Game) set(a uint32, bits uint8) { g.p8(a, g.d8(a)|bits) }
func (g *Game) off(a uint32, bits uint8) { g.p8(a, g.d8(a)&^bits) }

// lampless tells whether a goal keeps its lamp off for now.
func (g *Game) lampless(goal uint32) bool {
	return g.d32(g.vars()+modeScript) != 0 && g.d8(goal)&notInModes != 0
}

// darkenGoal puts the lamp of a goal out (2E82Fh).
func (g *Game) darkenGoal(goal uint32) {
	if lamp := g.d32(goal + goalLamp); lamp != 0 {
		g.darken(lamp)
		g.off(lamp+lampBlinks, 1)
	}
}

// open opens a goal for some frames.
func (g *Game) open(goal uint32, frames uint16) {
	g.p16(goal+goalTime, frames)
	listed := g.d8(goal)&goalListed != 0
	g.set(goal, goalListed)
	if listed {
		return
	}
	v := g.vars()
	g.p32(goal+goalNext, 0)
	if last := g.d32(v + openTail); last != 0 {
		g.p32(last+goalNext, goal)
	} else {
		g.p32(v+openHead, goal)
	}
	g.p32(v+openTail, goal)
}

// announce lights the lamp of a goal that opens, and the rest.
func (g *Game) announce(goal uint32) {
	if lamp := g.d32(goal + goalLamp); lamp != 0 && !g.lampless(goal) {
		g.signal(lamp)
	}
	g.effect(g.d32(goal + goalOpened))
	g.showNews(g.d32(goal + goalNews))
}

// openGoals counts the time of the open goals and closes them (2E8CDh).
func (g *Game) openGoals() {
	v := g.vars()
	mask := g.playerMask()
	prev := uint32(0)
	for goal := g.d32(v + openHead); goal != 0; {
		next := g.d32(goal + goalNext)
		left := g.s16(goal + goalTime)
		if g.d8(goal+goalOpen)&mask == 0 || left == 0 {
			g.off(goal+goalOpen, mask)
			g.p16(goal+goalTime, 0)
			g.darkenGoal(goal)
			g.off(goal, goalListed)
			g.p32(goal+goalNext, 0)
			if prev != 0 {
				g.p32(prev+goalNext, next)
			} else {
				g.p32(v+openHead, next)
			}
			if next == 0 {
				g.p32(v+openTail, prev)
			}
			goal = next
			continue
		}
		last := false // second
		if left > 0 {
			left--
			g.p16(goal+goalTime, uint16(left))
			last = uint16(left) <= g.d16(v+secondTicks)
		}
		switch {
		case g.lampless(goal):
		case last:
			g.darkenGoal(goal)
		case g.d8(goal+goalDone)&mask == 0:
			if lamp := g.d32(goal + goalLamp); lamp != 0 {
				g.set(lamp+lampOn, mask)
				g.set(lamp+lampBlinks, 2)
				g.p8(lamp+lampRate, slowBlink)
			}
		}
		prev, goal = goal, next
	}
}

// The kinds of goals that do more than their scripts.
const (
	giveBall = 1 + iota
	holdBonus
	collectBonus
	_
	multiplyBonus
	countUp
	giveAmount
	keepBonus
	doubleScore
	giveEach
	raiseAmount
	_
	doubleBonus
	giveRaised
	addAmount
	countAndGive
	runScript
	raiseAndCount
	giveTimed
	restartTime
	count
	showCount
	moreTime
	countDown
	takeAmount
	pickOne
	addOther
)

// What a player has beside the score, after it.
const (
	bonusEnd     = 0x10
	extraBalls   = 0x10
	bonusHeld    = 0x11
	bonusTimes   = 0x12
	bonusKept    = 0x14
	againLamp    = 0x290A
	randomNumber = 0xBAD4 // a variable of the program
)

// reach is called when what a goal is for happens (2D916h).
func (g *Game) reach(goal uint32) {
	v, mask := g.vars(), g.playerMask()
	if g.d8(goal+goalDone)&mask != 0 || g.d8(goal+goalOpen)&mask == 0 {
		return
	}
	g.off(goal+goalOpen, mask)
	g.addPoints(goal + goalPoints)
	if g.d8(goal)&staysOpen != 0 {
		g.set(goal+goalOpen, mask)
	} else {
		g.darkenGoal(goal)
	}
	g.showNews(g.d32(goal + goalText))
	if lamp := g.d32(goal + goalOther); lamp != 0 {
		g.set(lamp+lampOnToo, mask)
	}
	g.effect(g.d32(goal + goalEffect))

	rec, arg := g.record(), g.d32(goal+goalArg)
	switch g.d16(goal + goalKind) {
	case giveBall:
		if lamp := g.d32(g.d32(v + againLamp)); lamp != 0 {
			g.p8(lamp+lampOnToo, 0xFF)
		}
		g.p8(rec+extraBalls, g.d8(rec+extraBalls)+1)
	case holdBonus:
		if arg != 0 {
			g.p8(arg, 0xFF)
		}
		if lamp := g.d32(goal + goalOther); lamp != 0 {
			g.set(lamp+lampOn, mask)
		}
		g.p8(rec+bonusHeld, 0xFF)
	case collectBonus:
		g.addScore(rec + bonusEnd)
	case multiplyBonus:
		g.p16(rec+bonusTimes, uint16(arg))
	case countUp:
		g.countUp(goal, arg)
	case giveAmount:
		g.addScore(arg + counterStep)
	case keepBonus:
		g.p8(rec+bonusKept, 0xFF)
	case doubleScore:
		g.addScore(rec + 8)
	case giveEach:
		g.giveEach(arg, g.d16(goal+goalArg2))
	case raiseAmount:
		g.raise(arg)
	case doubleBonus:
		g.addDecimal(rec+bonusEnd, rec+bonusEnd)
		g.p8(scoreMade, 0xFF)
	case giveRaised:
		g.addScore(arg + counterMore)
	case addAmount:
		g.addDecimal(arg+counterMore, goal+goalAmount)
	case countAndGive:
		g.raise(arg)
		// The original takes the amount from the record that countUp used
		// last, which is not always the goal.
		g.addScore(g.d32(g.countUp(goal, arg)+goalArg) + counterStep)
	case runScript:
		g.show(arg)
	case raiseAndCount:
		g.raise(arg)
		g.countUp(goal, arg)
	case giveTimed:
		// a jackpot: it falls from here again
		g.p32(arg+slideFrom, g.d32(arg+slideValue))
		g.p32(arg+slideFrom+4, g.d32(arg+slideValue+4))
		g.addScore(arg + slideValue + 8)
	case restartTime:
		g.p16(arg+raisedTime, g.frames(g.d16(goal+goalArg2)))
	case count:
		g.count(goal, arg)
	case showCount:
		g.showCount(arg)
	case moreTime:
		if left := g.s16(v + modeTime); g.d8(v+modeWaits) != 0 && left >= 0 {
			// The original compares the wrong numbers: the time becomes
			// what should be added to it, or the most that there can be.
			g.p16(v+modeTime, min(g.frames(g.d16(goal+goalArg)), g.frames(g.d16(goal+goalArg+2))))
		}
	case countDown:
		p := uint32(g.player()) * 2
		if n := g.d16(arg + counterAll + p); n != 0 {
			g.p16(arg+counterAll+p, n-1)
			g.p16(arg+counterNow+p, g.d16(arg+counterNow+p)-1)
		}
	case takeAmount:
		g.subDecimal(arg+counterMore, goal+goalAmount)
	case pickOne:
		g.pickOne(arg)
	case addOther:
		g.addDecimal(arg+counterMore, g.d32(goal+goalArg2)+8)
	}
}

func (g *Game) player() int16 { return g.s16(g.vars() + playerBit) }

// A counter's record. Its steps follow it: how many it takes, a bit for each
// player who had it, a script and a lamp. After the last one there is
// a negative number.
const (
	counterFlags = 0x00
	counterStart = 0x02
	counterMax   = 0x04
	counterAll   = 0x06 // for each player: how many there were,
	counterNow   = 0x16 // and how many since it started again
	raisedTime   = 0x26 // frames until the amount is the first one again
	counterFirst = 0x28 // the amount at the start, 8 bytes,
	counterSum   = 0x30 // now,
	counterMore  = 0x38 // the end of it; and what is added to it
	counterStep  = 0x40 // the end of that; the most that it can be
	counterFull  = 0x48 // a script for when the counter is at its maximum,
	counterAgain = 0x4C // and for when all steps are done
	counterSteps = 0x50

	stepDone   = 0x02
	stepScript = 0x04
	stepLamp   = 0x08
	stepSize   = 0x0C

	stepLamps = 0x02 // flags: the lamps show the next step
	stepOnce  = 0x04
	stepsWrap = 0xFFFE // after the last step: start again
)

// raise adds the counter's step to its amount, up to the limit (2E13Dh).
func (g *Game) raise(c uint32) {
	const limit = 0x40
	g.addDecimal(c+counterStep, c+counterMore)
	if high := g.d32(c + limit); int32(high) >= 0 &&
		g.d32(c+limit-8) >= high && g.d32(c+limit-4) >= g.d32(c+limit+4) {
		g.p32(c+limit-8, high)
		g.p32(c+limit-4, g.d32(c+limit+4))
	}
}

// count counts one more and returns the step that is reached with it, or 0,
// and the record that the original used last (2E08Ch).
func (g *Game) count(goal, c uint32) (step, used uint32) {
	p := uint32(int32(g.player()) * 2)
	n, most := g.d16(c+counterAll+p), g.d16(c+counterMax)
	if most != 0 && n == most {
		return 0, goal
	}
	n++
	g.p16(c+counterAll+p, n)
	g.p16(c+counterNow+p, g.d16(c+counterNow+p)+1)
	if script := g.d32(c + counterFull); most != 0 && n >= most && script != 0 {
		g.show(script)
		goal = c
	}
	return g.nextStep(goal, c)
}

// countUp counts and runs the script of the step (2DCA1h).
func (g *Game) countUp(goal, c uint32) (used uint32) {
	step, used := g.count(goal, c)
	if step != 0 {
		if g.d8(c)&stepOnce != 0 {
			g.set(step+stepDone, g.playerMask())
		}
		g.show(g.d32(step + stepScript))
	}
	return used
}

// nextStep looks for the step for the count. Steps that the player had count
// by themselves (2DD8Ah).
func (g *Game) nextStep(used, c uint32) (uint32, uint32) {
	mask := g.playerMask()
	now := c + counterNow + uint32(int32(g.player())*2)
	lamps := g.d8(c)&stepLamps != 0
	for {
		n, left := g.d16(now), false
		step := c + counterSteps
		for g.s16(step) >= 0 {
			done := g.d8(step+stepDone)&mask != 0
			left = left || !done
			at, lamp := g.d16(step), uint32(0)
			if lamps {
				lamp = g.d32(step + stepLamp)
			}
			switch {
			case n < at:
				return 0, used
			case n > at:
				if lamp != 0 {
					g.darken(lamp)
					used = lamp
				}
				step += stepSize
			case !done:
				if lamp != 0 {
					g.signal(lamp)
					used = lamp
				}
				return step, used
			default:
				n++
				g.p16(now, g.d16(now)+1)
			}
		}
		if g.d16(step) != stepsWrap {
			return 0, used
		}
		g.p16(now, g.d16(now)-g.d16(step+2))
		if left {
			continue
		}
		if script := g.d32(c + counterAgain); script != 0 {
			g.show(script)
			used = c
		}
		g.resetCounter(c)
		for step = c + counterSteps; g.s16(step) >= 0; step += stepSize {
			g.off(step+stepDone, mask)
		}
		return 0, used
	}
}

// resetCounter puts a counter back to its start, but not the steps.
func (g *Game) resetCounter(c uint32) {
	g.resetAmount(c)
	g.setCount(c, g.d16(c+counterStart))
	g.p32(c+counterMore, 0)
	g.p32(c+counterMore+4, 0)
}

func (g *Game) resetAmount(c uint32) {
	g.p32(c+counterSum, g.d32(c+counterFirst))
	g.p32(c+counterSum+4, g.d32(c+counterFirst+4))
}

func (g *Game) setCount(c uint32, n uint16) {
	p := uint32(int32(g.player()) * 2)
	g.p16(c+counterAll+p, n)
	g.p16(c+counterNow+p, n)
}

// showCount runs the script of the step that the counter is at (2E5B7h).
func (g *Game) showCount(c uint32) {
	n := g.d16(c + counterNow + uint32(int32(g.player())*2))
	step := c + counterSteps
	for g.s16(step) >= 0 && n > g.d16(step) {
		step += stepSize
	}
	if g.s16(step) < 0 || n != g.d16(step) {
		return
	}
	if g.d8(c)&stepOnce != 0 {
		g.set(step+stepDone, g.playerMask())
	}
	if lamp := g.d32(step + stepLamp); g.d8(c)&stepLamps != 0 && lamp != 0 {
		g.darken(lamp)
	}
	g.show(g.d32(step + stepScript))
}

// giveEach gives the counter's amount for each of the last most counts
// (2E6EAh). It takes only the last ones off the counter: of more, all stay.
func (g *Game) giveEach(c uint32, most uint16) {
	all := c + counterAll + uint32(int32(g.player())*2)
	if n := g.d16(all); int16(n-most) < 0 {
		most = n
		g.p16(all, 0)
	}
	if int16(most-1) < 0 {
		return
	}
	for range most {
		g.addScore(c + counterStep)
	}
}

// pickOne runs one of the scripts of a list by chance (2E51Dh). Each has its
// flags, the number up to which it is taken, and the script. Those that can be
// taken once are free again with the next ball. On The Vikings that is all of
// them, and the original hangs when a ball takes them all and one more; here
// they are free again then too.
func (g *Game) pickOne(list uint32) {
	const (
		once, was = 1, 2
		again     = 0x5D
	)
	for n, tries := g.d16(randomNumber), 0; ; n, tries = n+again, tries+1 {
		n &= 0xFF
		if tries == 0x100 { // n has had every value
			g.freePicks(list)
		}
		e := list
		for n >= g.d16(e+2) {
			e += 8
		}
		flags := g.d8(e)
		if flags&once != 0 {
			g.p8(e, flags|was)
			if flags&was != 0 {
				continue
			}
		}
		g.show(g.d32(e + 4))
		return
	}
}

// A slide's record: a value that moves to its end, each number 8 bytes.
const (
	slideMoves = 0x00
	slideDown  = 0x01
	slideValue = 0x02
	slideStep  = 0x22 // the end of it
	slideEnd   = 0x12
	slideFrom  = 0x22

	slideList = 0x290E
)

// slides moves the values that change by themselves (2EAC9h).
func (g *Game) slides() {
	for p := g.d32(g.vars() + slideList); g.d32(p) != 0; p += 4 {
		s := g.d32(p)
		if g.d8(s+slideMoves) == 0 {
			continue
		}
		at, end := s+slideValue, s+slideEnd
		high, low := g.d32(end), g.d32(end+4)
		if g.d8(s+slideDown)&1 == 0 {
			g.addDecimal(at+8, s+slideStep)
			if g.d32(at) < high || g.d32(at+4) < low {
				continue
			}
		} else if !g.subDecimal(at+8, s+slideStep) && (g.d32(at) > high || g.d32(at+4) > low) {
			continue
		}
		g.p32(at, high)
		g.p32(at+4, low)
		g.p8(s+slideMoves, 0)
	}
}

// freePicks lets pickOne take all of a list's scripts again.
func (g *Game) freePicks(list uint32) {
	const last = 0x100
	for g.off(list, 2); g.d16(list+2) < last; g.off(list, 2) {
		list += 8
	}
}
