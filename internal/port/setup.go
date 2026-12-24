package port

// A new game, and each new ball, puts back what the balls before have changed.
// For a ball, some things stay as the player has left them.

const (
	allBalls   = 0x10AE // from vars: the records of the balls
	ballSize   = 0x76
	mostBalls  = 13
	allGoals   = 0x28E2 // from vars: lists that end with 0
	slideLists = 0x28EA

	showRing = 0xF618 // a variable of the program: the memory of showList
)

// resetBalls takes all balls back to the plunger (29AB3h).
func (g *Game) resetBalls() {
	b := ball{g, g.vars() + allBalls}
	for range mostBalls {
		g.toPlunger(b)
		b.p8(ballStuck, 0)
		b.p8(ballGone, 0)
		b.p8(ballNew, 0)
		b.a += ballSize
	}
	g.p32(regBall, b.a)
}

// each calls f for the entries of a list that ends with 0.
func (g *Game) each(list uint32, f func(uint32)) {
	for ; g.d32(list) != 0; list += 4 {
		f(g.d32(list))
	}
}

// resetLamps puts the lamps out, but for a ball not those of groups that stay
// (29AF9h, 29BE1h).
func (g *Game) resetLamps(newGame bool) {
	const stays = 4 // a flag of a group
	v := g.vars()
	list := g.d32(v + lampGroups)
	g.p32(v+lampGroup, list)
	g.p16(v+lampNo, 0xFFFF)
	no := uint32(0)
	g.each(list, func(group uint32) {
		flags := g.d8(group + groupFlags)
		g.p8(group+groupFlags, flags&6)
		for l := g.d32(group); l != 0; l = g.d32(l + lampNext) {
			if newGame || flags&stays == 0 {
				if g.d8(l+lampBlinks)&lampNotDrawn == 0 {
					g.switchLamp(l, false)
				}
				g.p8(v+lampSeen+no, 0)
				g.p8(l+lampOnToo, 0)
			}
			g.p8(l+lampLeft, 0)
			g.p8(l+lampRate, 0)
			g.p8(l+lampOn, 0)
			g.p8(l+lampLit, 0xFF)
			g.off(l+lampBlinks, 3)
			no++
		}
	})
	g.p32(v+blinkTop, v+blinkTop+4)
	g.p32(v+groupTop, v+groupTop+4)
}

// resetGoals closes the goals, but for some that are open from the start or
// that the player has opened (29ED6h, 29CE3h), and ends the scripts.
func (g *Game) resetGoals(newGame bool) {
	const (
		keepsOpen = 0x01 // flags, for the next ball
		keepsDone = 0x20
	)
	v := g.vars()
	bit := uint8(1) << (g.d8(v+playerBit) & 7)
	g.p32(v+openHead, 0)
	g.p32(v+openTail, 0)
	g.each(g.d32(v+allGoals), func(goal uint32) {
		flags := g.d8(goal)
		if newGame || flags&keepsDone == 0 {
			if newGame {
				g.p8(goal+goalDone, 0)
			} else {
				g.off(goal+goalDone, bit)
			}
		}
		if newGame {
			g.p8(goal+goalOpen, 0)
		} else if flags&keepsOpen == 0 {
			g.off(goal+goalOpen, bit)
		}
		if flags&staysLit != 0 {
			g.p8(goal+goalOpen, 0xFF)
		}
		open := g.d8(goal+goalOpen)&bit != 0
		if !newGame || !open { // else the last one may lead to an old one
			g.p32(goal+goalNext, 0)
		}
		if !open {
			g.off(goal, goalListed)
			return
		}
		g.p16(goal+goalTime, forever)
		if lamp := g.d32(goal + goalLamp); lamp != 0 {
			g.signal(lamp)
			g.p8(lamp+lampLit, 0xFF)
		}
		g.set(goal, goalListed)
		if last := g.d32(v + openTail); last != 0 {
			g.p32(last+goalNext, goal)
		} else {
			g.p32(v+openHead, goal)
		}
		g.p32(v+openTail, goal)
	})
	g.resetScripts()
}

// resetScripts forgets scripts and modes (29E45h).
func (g *Game) resetScripts() {
	v := g.vars()
	g.p32(v+scriptNow, 0)
	g.p32(v+showList, showRing)
	g.p32(showRing, 0)
	g.p16(v+showNext, 0)
	g.p16(v+showNow, 0)
	g.p32(v+modeScript, 0)
	g.p16(v+modeTime, 0)
	g.p16(v+modeTime+2, 0)
	g.p32(v+modeGoal, 0)
	g.p16(v+modeLate, 0)
	g.p8(v+modeRuns, 0)
	g.p8(v+modeWaits, 0)
	g.p8(v+modeEnds, 0)
	g.p32(v+backAnimation, 0)
	g.p32(v+background, 0)
}

// resetCounters starts the counters again. For a ball, those that stay keep
// their count, and what that has added to their amount (29FFAh, 2A113h).
func (g *Game) resetCounters(newGame bool) {
	const (
		stays      = 1 // flags
		staysCount = 8
		first      = 0x28 // the amount at the start,
		amount     = 0x30 // what each count adds,
		sum        = 0x38 // and all of it
		counts     = 0x06 // of the players, and what is left of them
		left       = 0x16
		ticks      = 0x26
	)
	v := g.vars()
	player := uint32(g.d16(v + playerBit))
	g.each(g.d32(v+countdowns), func(c uint32) {
		flags := g.d8(c)
		if newGame {
			flags = 0
		}
		g.p32(c+sum, 0)
		g.p32(c+sum+4, 0)
		g.p16(c+ticks, 0)
		if flags&stays != 0 {
			for n := g.s16(c + counts + 2*player); n > 0; n-- {
				g.addDecimal(c+sum+8, c+amount+8)
			}
			return
		}
		g.p32(c+amount, g.d32(c+first))
		g.p32(c+amount+4, g.d32(c+first+4))
		if flags&staysCount != 0 {
			return
		}
		n := g.d16(c + counterStart)
		from, to := player, player
		if newGame {
			from, to = 0, 7
		}
		for p := from; p <= to; p++ {
			g.p16(c+counts+2*p, n)
			g.p16(c+left+2*p, n)
		}
		for step := c + counterSteps; g.s16(step) >= 0; step += stepSize {
			g.p8(step+stepDone, 0)
		}
	})
	g.each(g.d32(v+slideLists), func(s uint32) {
		const last = 0x100
		for g.off(s, 2); g.d16(s+2) < last; g.off(s, 2) {
			s += 8
		}
	})
}

// resetDisplay forgets what the display shows (2A30Eh).
func (g *Game) resetDisplay() {
	v := g.vars()
	g.endProgram()
	g.p16(v+priority, 0)
	g.p8(v+waiting, 0)
	g.p16(v+loopsLeft, 0)
	g.p32(v+background, 0)
	g.p32(v+backAnimation, 0)
	g.p32(v+displayAll, displayRing)
	g.p32(displayRing, 0)
	g.p16(v+displayIn, 0)
	g.p16(v+displayAt, 0)
	g.clearDisplay()
}

// resetTargets brings the drop targets up and empties the stacks (2A39Ah,
// 2A421h).
func (g *Game) resetTargets(newGame bool) {
	const surfaces = 0xC0
	v := g.vars()
	list := g.d32(v + triggers1)
	for range surfaces {
		t := g.d32(list)
		list += 4
		// for a ball the original looks at a bit of the lamp's address
		if t != 0 && g.d16(t) == triggerDrop && (newGame || g.d8(t+4)&1 == 0) {
			g.p8(t+dropDown, 0)
			g.setDrop(t, 0)
		}
	}
	g.p32(regBall, list)
	g.p32(v+raiseTop, raiseBottom)
	g.p32(v+redrawTop, redrawBottom)
	g.p32(v+holeEvents, holesBottom)
}

// setupRoutines are those of this file, as the original's code calls them.
func (g *Game) setupRoutines() []Routine {
	with := func(f func(bool), newGame bool) func() { return func() { f(newGame) } }
	return []Routine{
		{Addr: 0x29AB3, Name: "resetBalls", Run: g.resetBalls},
		{Addr: 0x29AF9, Name: "resetLamps (game)", Run: with(g.resetLamps, true)},
		{Addr: 0x29BE1, Name: "resetLamps (ball)", Run: with(g.resetLamps, false)},
		{Addr: 0x29CE3, Name: "resetGoals (ball)", Run: with(g.resetGoals, false)},
		{Addr: 0x29ED6, Name: "resetGoals (game)", Run: with(g.resetGoals, true)},
		{Addr: 0x29FFA, Name: "resetCounters (game)", Run: with(g.resetCounters, true)},
		{Addr: 0x2A113, Name: "resetCounters (ball)", Run: with(g.resetCounters, false)},
		{Addr: 0x2A30E, Name: "resetDisplay", Run: g.resetDisplay},
		{Addr: 0x2A39A, Name: "resetTargets (game)", Run: with(g.resetTargets, true)},
		{Addr: 0x2A421, Name: "resetTargets (ball)", Run: with(g.resetTargets, false)},
	}
}
