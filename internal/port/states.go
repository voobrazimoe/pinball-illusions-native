package port

// The state of a table, which decides what a frame does. Most states run for
// one frame; some wait inside for more of them.
const (
	stateSetup = 2 + iota // of a game
	stateNames            // the high scores
	statePlay
	stateBonus
	stateServe
	stateRelaunch // a ball was lost too early
	stateAgain    // an extra ball
	stateVideo

	stateAttract = 1
)

// Variables of the states, from vars.
const (
	gameState   = 0x8E
	leaveTable  = 0x8D
	musicOn     = 0x91
	betweenBall = 0x92
	newRecord   = 0x93

	players    = 0xD70
	ballsUsed  = 0xD38
	canJoin    = 0xD30 // more players can
	records    = 0xD7A // of the players
	recordSize = 0x16
	lastPlayer = 0xE2A // those whose scores are shown yet
	showScores = 0xE34 // FFh: GAME OVER, 1: a player's score, 0: the rest
	attractNow = 0xE35 // 1: the first text, 0: it runs, FFh: the high scores
	attractFor = 0xE36
	safeTime   = 0xE42 // seconds
	freeze     = 0xFC5
	highScores = 0xCFC // 5 of a name, 3 letters, and a score
	scoreSize  = 10
	scoreCount = 5

	// keys
	keyEscape = 0xE47
	keyDelete = 0xE54
	keyYes    = 0xE5B
	keyPause  = 0xE5F
	keySound  = 0xE78
	keyStart  = 0xE81 // F1 to F8
	keyDebug  = 0xEC5
	keyJoin   = 0xEE2

	bonusScore  = 0x2AD0 // the end of the bonus times its factor,
	bonusSum    = 0x2AC8 // and of what the count made of it
	bonusCount  = 0x2926 // a routine of the table that shows it
	attractText = 0x292A
	serveMusic  = 0x292E
	namesMusic  = 0x2936
	recordMusic = 0x293A
	videoMusic  = 0x293E
	resetTable  = 0x2946 // routines of the table for a new game,
	resetBall   = 0x294A // and for each ball
	videoNext   = 0x2A75
	timeShown   = 0x2A78
	textColumn  = 0x2A84 // where the attract mode's text begins
	textStep    = 0x2A88
	textLine    = 0x2A8A
)

// Variables of the program.
const (
	keyTyped    = 0xA016 // the last key's code
	soundOff    = 0x9C4E
	overlay     = 0x2BAD3
	pauseFrames = 0x2B6C3
	bonusFrames = 0x2C0C3
	bonusLeast  = 0x2C0C5
	scoreShown  = 0x2A6E4
	scoreFrames = 0x2A6E6
	roundLast   = 0x2A928
	roundsLeft  = 0x2A92A
	nameFirst   = 0x2ADF0
	nameLength  = 0x2AFE0
	nameFrames  = 0x2B03E
	nameTyped   = 0x2B09D
	nameKeys    = 0x2B0A2 // the letters of the keys, FFh for others
)

// Texts, each with its place on the display. Some have digits to fill in.
const (
	textGameOver   = 0x2A92C
	textReallyQuit = 0x2A93E
	textPlayer     = 0x2A95A
	textPlayerNo   = 0x2A965
	textRecord     = 0x2A968
	textRecordNo   = 0x2A970
	textRecordName = 0x2A972
	textGotA       = 0x2B040
	textGotANo     = 0x2B04F
	textHighScore  = 0x2B058
	textEnter      = 0x2B06A
	textEnterNo    = 0x2B079
	textEnterName  = 0x2B07C
	textName       = 0x2B094
	textPaused     = 0x2B6C5
	textAnyButton  = 0x2B6DA
	textEscape     = 0x2B6FC
	textDontMove   = 0x2BB2B
	textExtraBall  = 0x2BBB2
	textOne        = 0x2B38A // PLAYER and its number
	numberOne      = 0x2B39A
	textMany       = 0x2B39C // PLAYERS
	numberMany     = 0x2B3AD
	textBall       = 0x2B3AE
	numberBall     = 0x2B3BC
)

// Routines that draw and play, not ported yet.
const (
	waitFrame    = 0x29889 // for the retrace; then it draws the balls
	scroll       = 0x301C9
	scrollShow   = 0x30114 // up and down, without a game
	keysNow      = 0x156C3
	nudgeNow     = 0x14DE1
	drawLamps    = 0x2EF7A
	drawTargets  = 0x30784
	drawRest     = 0x14C45
	restFlippers = 0x1048B
	runDisplay   = 0x2F35C
	runEffects   = 0x27A0E
	drawScore    = 0x2758B
	clearDisplay = 0x2FBA8
	printText    = 0x27783
	setNumber    = 0x30368
	bigNumber    = 0x275E4
	smallNumber  = 0x275D7
	playMusic    = 0x2F85C
	silence      = 0x28388
	unsilence    = 0x283A3
	stopTrack    = 0x9C6C
	goOnTrack    = 0x9CA6
	pictureFile  = 0x26A6D
	eraseBall    = 0x14DD6
	ballShadow   = 0x2994A
	ballPicture  = 0x2996F
	ballEffect   = 0x10080
)

func (g *Game) run(routines ...uint32) {
	for _, r := range routines {
		g.original(r)
	}
}

func (g *Game) print(text uint32) { g.p32(regA0, text); g.original(printText) }
func (g *Game) music(record uint32) {
	g.p32(regA0, record)
	g.original(playMusic)
}

// number puts one into a text.
func (g *Game) number(text uint32, n uint16) {
	g.p32(regA0, text)
	g.p16(regD0, n)
	g.original(setNumber)
}

// score draws the score at a large or small.
func (g *Game) score(routine, a uint32, x, y, font, align uint16) {
	const regD3, regD4, regD5 = 0x2C, 0x30, 0x34
	g.p32(regA0, a)
	g.p16(regD3, x)
	g.p16(regD4, y)
	g.p16(regD5, font)
	g.p16(regD6, align)
	g.original(routine)
}

func (g *Game) setState(s uint16) { g.p16(g.vars()+gameState, s) }

// pressed tells whether a key was, and forgets it.
func (g *Game) pressed(key uint32) bool {
	a := g.vars() + key
	if g.d8(a) == 0 {
		return false
	}
	g.p8(a, 0)
	return true
}

// tableFrame waits for the next frame and moves the balls.
func (g *Game) tableFrame() {
	g.run(waitFrame, scroll, keysNow, nudgeNow, drawLamps, drawTargets, drawRest)
}

func (g *Game) blinkAll() {
	g.blinkLamps()
	g.blinkGroups()
}

// rules is what the balls' places mean (2B4B9h).
func (g *Game) rules() {
	g.zones()
	g.triggers()
	g.scripts()
	g.launch()
	g.blinkAll()
	g.openGoals()
	g.mode()
	g.slides()
	g.countDown()
	g.waitTimers()
}

// setup starts a game with all players (2A976h).
func (g *Game) setup() {
	v := g.vars()
	g.p16(v+ballNumber, g.d16(v+lastBall))
	g.p16(v+ballsUsed, 0)
	g.p16(v+playerBit, 0)
	g.p16(v+playerMask, 1)
	g.p32(v+playerRecord, v+records)
	for i := range uint32(8) {
		rec := v + records + i*recordSize
		for j := range uint32(4) {
			g.p32(rec+4*j, 0)
		}
		g.p8(rec+extraBalls, 0)
		g.p8(rec+bonusHeld, 0)
		g.p16(rec+bonusTimes, 0)
		g.p8(rec+bonusKept, 0)
	}
	g.run(0x29AB3, 0x29AF9, 0x29FFA, 0x29ED6, 0x2A39A, 0x2A30E)
	g.p16(v+ballCount, 1)
	g.p8(v+launched, 0xFF)
	g.p8(v+relaunched, 0)
	g.p16(v+ballsToCome, 0)
	g.p8(v+canJoin, 0xFF)
	g.sound(launchEffect)
	g.p8(v+gameOver, 0xFF)
	g.original(g.d32(v + resetTable))
	g.p16(v+timeShown, 0)
	g.setState(stateServe)
}

// serve waits for the launch of a ball (2B1DCh).
func (g *Game) serve() {
	v := g.vars()
	g.p16(v+saveTime, g.frames(g.d16(v+safeTime)))
	g.p8(v+newBall, 0xFF)
	g.music(g.d32(v + serveMusic))
	for {
		g.tableFrame()
		g.moveBalls()
		g.zones()
		g.launch()
		g.run(clearDisplay)
		if g.d8(v+canJoin) == 0 {
			g.number(numberOne, g.d16(v+playerBit)+1)
			g.print(textOne)
		} else {
			g.number(numberMany, g.d16(v+players))
			g.print(textMany)
		}
		g.number(numberBall, g.d16(v+ballsUsed)+1)
		g.print(textBall)
		g.run(drawScore)
		g.blinkAll()
		g.join()
		if g.pressed(keyEscape) {
			g.p8(v+attractNow, 1)
			g.setState(stateAttract)
			g.p16(v+textStep, 1)
			g.p16(v+textLine, 0)
			g.p16(v+textColumn, 0xFFFE)
			return
		}
		if g.d8(v+launched) == 0 {
			break
		}
	}
	g.p16(v+timeShown, 0)
	g.p8(v+videoNext, 0)
	g.setState(statePlay)
}

// startKey looks for F1 to F8 and tells for how many players it was, or 0.
func (g *Game) startKey() uint16 {
	for n := uint16(8); n > 0; n-- {
		if g.pressed(keyStart + uint32(n) - 1) {
			return n
		}
	}
	return 0
}

// join lets more players in while the first ball is played (2B3BEh).
func (g *Game) join() {
	const most = 8
	v := g.vars()
	if g.d8(v+canJoin) != 0 {
		if n := g.startKey(); n != 0 {
			g.p16(v+players, n)
		} else if g.pressed(keyJoin) {
			g.p16(v+players, g.d16(v+players)+1)
		}
	}
	g.p16(v+players, min(g.d16(v+players), most))
}

// play is a frame with balls in play (2B76Eh).
func (g *Game) play() {
	v := g.vars()
	g.tableFrame()
	if g.d8(v+keyEscape) != 0 {
		g.p8(v+leaveTable, 0xFF)
		g.p8(overlay, 0)
		g.setState(stateNames)
		return
	}
	if g.pressed(keyDebug) && g.d8(v+launched) == 0 {
		g.p32(regBall, g.d32(v+ballList))
		g.toPlunger(ball{g, g.d32(regBall)})
		g.p8(v+launched, 0xFF)
	}
	if g.d8(v+freeze) == 0 {
		g.moveBalls()
		if g.lostAll() {
			g.lost()
			return
		}
	}
	g.rules()
	g.pause()
	g.run(runDisplay, runEffects)
	if g.d8(v+freeze) != 0 {
		g.p16(v+saveTime, 1)
		g.saveLamp()
	} else if n := g.d16(v + saveTime); n != 0 {
		g.p16(v+saveTime, n-1)
		g.saveLamp()
	}
	g.join()
	if g.d8(v+videoNext) != 0 {
		g.music(g.d32(v + videoMusic))
		g.setState(stateVideo)
	}
}

// saveLamp blinks while a lost ball comes back, faster at the end.
func (g *Game) saveLamp() {
	const lampSave = 4
	v := g.vars()
	lamp := g.d32(g.d32(v+againLamp) + lampSave)
	if lamp == 0 {
		return
	}
	on := uint8(0)
	switch n := g.d16(v + saveTime); {
	case n > 100:
		on = uint8(n >> 2 & 1)
	case n > 50:
		on = uint8(n & 1)
	}
	g.p8(lamp, on)
}

// lostAll takes the balls that fell out of the table away, and tells whether
// none is left (2C0C7h).
func (g *Game) lostAll() bool {
	v := g.vars()
	n := g.d16(v+ballCount) + g.d16(v+ballsToCome)
	if n == 0 {
		return true
	}
	last := index(v+ballList, int(int16(n-1)), 4)
	p := v + ballList
	for ; n > 0; n-- {
		g.p16(v+ballsLeft, n)
		b := ball{g, g.d32(p)}
		g.p32(regBall, b.a)
		p += 4
		if b.d8(ballGone) == 0 {
			continue
		}
		b.p8(ballGone, 0)
		g.sound(ballEffect)
		p -= 4
		g.p32(p, g.d32(last))
		g.p32(last, b.a)
		g.run(eraseBall, ballShadow, ballPicture)
		left := g.d16(v+ballCount) - 1
		g.p16(v+ballCount, left)
		if left == 0 {
			return true
		}
		if g.d16(v+saveTime) != 0 {
			g.p16(v+ballsToCome, g.d16(v+ballsToCome)+1)
		}
	}
	g.p16(v+ballsLeft, 0)
	return false
}

// lost lets the display and the scripts finish after the last ball.
func (g *Game) lost() {
	v := g.vars()
	if lamp := g.d32(g.d32(v+againLamp) + 4); lamp != 0 {
		g.p8(lamp, 0)
	}
	frame := func() {
		g.tableFrame()
		g.moveBalls()
		g.rules()
		g.pause()
		g.run(runDisplay, runEffects)
	}
	next := func(list, at uint32) uint32 { return g.d32(index(g.d32(v+list), int(g.s16(v+at)), 4)) }
	busy := func() bool { return next(displayAll, displayAt) != 0 || g.d32(v+displayNow) != 0 }
	if g.d16(v+saveTime) != 0 {
		for frame(); busy(); {
			frame()
		}
		if l := g.d32(v + newsLayout); l != 0 {
			g.p16(l+0x12, g.d16(l+0x22))
			g.p32(l+0x16, 0)
		}
		g.p16(v+ballsToCome, g.d16(v+ballsToCome)+1)
		g.setState(stateRelaunch)
		return
	}
	g.p8(v+modeEnds, 0xFF)
	g.p8(overlay, 0xFF)
	for frame(); busy() || next(showList, showNow) != 0 || g.d32(v+modeScript) != 0; {
		frame()
	}
	g.p8(v+modeEnds, 0)
	g.p8(overlay, 0)
	g.setState(stateBonus)
}

// relaunch waits until a ball that was lost early is back in play (2BAD5h).
func (g *Game) relaunch() {
	v := g.vars()
	g.tableFrame()
	g.moveBalls()
	g.rules()
	g.pause()
	g.run(clearDisplay)
	g.print(textDontMove)
	g.join()
	if g.d16(v+ballCount) != 0 && g.d8(v+launched) == 0 {
		g.setState(statePlay)
	}
}

// again waits for the launch of an extra ball (2BB3Eh).
func (g *Game) again() {
	v := g.vars()
	g.p8(v+newBall, 0xFF)
	g.music(g.d32(v + serveMusic))
	for first := true; first || g.d8(v+launched) != 0; first = false {
		g.tableFrame()
		g.moveBalls()
		g.zones()
		g.launch()
		g.blinkAll()
		g.openGoals()
		g.join()
		g.run(clearDisplay)
		g.print(textExtraBall)
	}
	g.setState(statePlay)
}

// pause does the keys for the sound and for a pause, which it waits in
// (2B4ECh).
func (g *Game) pause() {
	const blink = 0x100
	v := g.vars()
	if g.pressed(keySound) {
		g.p8(soundOff, g.d8(soundOff)^1)
	}
	if g.d8(v+keyPause) == 0 {
		g.p8(v+musicOn, 0xFF)
		return
	}
	g.p16(pauseFrames, 0)
	g.p8(keyTyped, 0)
	g.p8(v+musicOn, 0)
	g.run(silence, stopTrack)
	for {
		g.p16(pauseFrames, g.d16(pauseFrames)+1)
		if g.pressed(keyDebug) {
			g.run(pictureFile)
			g.p8(keyTyped, 0)
		}
		if g.d8(v+keyEscape) != 0 {
			if g.quit(scroll) {
				return
			}
			g.p8(v+keyYes, 0)
			g.p8(keyTyped, 0)
			continue
		}
		if g.d8(keyTyped) != 0 {
			break
		}
		const regA6 = 0x18
		a6 := g.d32(regA6)
		g.run(pictureFile)
		g.p32(regVars, v)
		g.p32(regA6, a6)
		g.run(waitFrame, scroll, keysNow, clearDisplay)
		g.print(textPaused)
		if g.d16(pauseFrames)&blink != 0 {
			g.print(textEscape)
		} else {
			g.print(textAnyButton)
		}
	}
	g.run(unsilence, goOnTrack)
	g.p8(v+keyPause, 0)
	g.p8(v+musicOn, 0xFF)
}

// quit asks whether to leave the table. Any key but Y goes on.
func (g *Game) quit(scroll uint32) bool {
	v := g.vars()
	g.p8(v+keyEscape, 0)
	g.p8(v+keyYes, 0)
	g.p8(keyTyped, 0)
	for {
		g.run(waitFrame, scroll, keysNow, restFlippers, clearDisplay)
		g.print(textReallyQuit)
		if g.d8(v+keyYes) != 0 {
			g.p8(v+leaveTable, 0xFF)
			return true
		}
		if g.d8(keyTyped) != 0 {
			g.run(clearDisplay)
			return false
		}
	}
}

// bonus counts the bonus and gives the next ball, to the next player if there
// is no extra ball (2BBC6h).
func (g *Game) bonus() {
	v := g.vars()
	g.p8(v+betweenBall, 0xFF)
	g.p8(v+gameOver, 0)
	g.countBonus()
	g.p8(v+videoNext, 0)
	g.p16(v+timeShown, 0)
	rec := g.record()
	if n := g.d8(rec + extraBalls); n != 0 {
		g.p8(rec+extraBalls, n-1)
		g.setState(stateAgain)
	} else {
		g.p8(v+canJoin, 0)
		next := g.d16(v+playerBit) + 1
		g.p16(v+playerMask, g.d16(v+playerMask)<<1)
		if next >= g.d16(v+players) {
			next = 0
			g.p16(v+playerMask, 1)
			left := g.d16(v+ballNumber) - 1
			g.p16(v+ballNumber, left)
			if left == 0 {
				g.run(0x29AF9)
				g.setState(stateNames)
				g.p8(v+gameOver, 0)
				return
			}
			g.p16(v+ballsUsed, g.d16(v+ballsUsed)+1)
		}
		g.p16(v+playerBit, next)
		rec = v + records + uint32(next)*recordSize
		g.p32(v+playerRecord, rec)
		g.setState(stateServe)
	}
	g.p32(regA0, rec)
	g.run(0x29AB3, 0x29BE1, 0x2A113, 0x29CE3, 0x2A30E, 0x2A421)
	g.newBonus()
	if g.d8(rec+extraBalls) != 0 {
		if lamp := g.d32(g.d32(v + againLamp)); lamp != 0 {
			g.p8(lamp+lampOnToo, 0xFF)
		}
	}
	g.p16(v+ballCount, 1)
	g.p8(v+launched, 0xFF)
	g.p16(v+saveTime, 0)
	g.p8(v+relaunched, 0)
	g.p16(v+ballsToCome, 0)
	g.p8(v+betweenBall, 0)
	g.sound(launchEffect)
	g.original(g.d32(v + resetBall))
	g.p8(v+gameOver, 0xFF)
}

// newBonus starts the bonus again, unless the player may keep it (2A4B1h).
func (g *Game) newBonus() {
	rec := g.record()
	if g.d8(rec+bonusHeld) == 0 {
		g.p32(rec+bonusEnd-8, 0)
		g.p32(rec+bonusEnd-4, 0)
	}
	g.p8(rec+bonusHeld, 0)
	if g.d8(rec+bonusKept) == 0 {
		g.p16(rec+bonusTimes, 0)
	}
	g.p8(rec+bonusKept, 0)
}

// countBonus shows the bonus and gives it (2BD95h).
func (g *Game) countBonus() {
	v := g.vars()
	if g.d8(v+videoNext) == 0 {
		for i := range uint32(4) {
			g.p32(v+bonusSum-8+4*i, 0)
		}
		rec := g.record()
		for range max(g.d16(rec+bonusTimes), 1) {
			g.addDecimal(v+bonusScore, rec+bonusEnd)
		}
		g.run(waitFrame, scroll, keysNow, restFlippers)
		g.blinkAll()
		g.run(drawLamps, clearDisplay)
		g.p8(keyTyped, 0)
		g.p32(regBall, gameHelp)
		g.original(g.d32(v + bonusCount))
		g.run(clearDisplay)
		g.addDecimal(g.record()+8, v+bonusSum)
		g.playerScore(g.d16(v+playerBit), g.record()+8)
	}
	if g.d16(v+players) != 1 {
		g.showBonus()
	}
}

// playerScore shows a player's number and score.
func (g *Game) playerScore(player uint16, score uint32) {
	g.p8(textPlayerNo, '1'+uint8(player))
	g.print(textPlayer)
	g.score(bigNumber, score, 320, 2, 1, 1)
}

// showBonus waits 1.5 seconds, or less if a key is pressed after half of one
// (2C037h).
func (g *Game) showBonus() {
	const time = 75 // at 50 frames in a second
	v := g.vars()
	defer g.p32(regBall, g.d32(regBall)) // the lamps use it
	g.p16(bonusFrames, uint16(time*uint32(g.d16(v+secondTicks))/50))
	g.p16(bonusLeast, g.d16(v+secondTicks)>>1)
	for {
		g.run(waitFrame, scroll, keysNow, restFlippers)
		g.blinkAll()
		g.run(drawLamps)
		if n := g.d16(bonusLeast); n != 0 {
			g.p16(bonusLeast, n-1)
		} else if g.d8(keyTyped) != 0 {
			return
		}
		n := g.d16(bonusFrames) - 1
		g.p16(bonusFrames, n)
		if n == 0 {
			return
		}
	}
}

// attract is a frame without a game (2A4F8h).
func (g *Game) attract() {
	v := g.vars()
	g.p8(v+gameOver, 0)
	g.p16(v+players, 0)
	if g.pressed(keyDebug) {
		g.run(pictureFile)
		g.p8(keyTyped, 0)
	}
	g.run(waitFrame, scrollShow, keysNow, restFlippers)
	if g.d8(v+showScores) != 0 {
		g.lastScores()
	} else {
		g.run(runDisplay, runEffects)
		switch now := g.d8(v + attractNow); {
		case now&0x80 != 0:
			g.showRecords()
		case now != 0:
			g.p8(v+attractNow, 0)
			g.showNews(g.d32(v + attractText))
		case g.d32(v+displayNow) == 0:
			g.p8(v+attractNow, 0xFF)
			g.p16(scoreShown, 0)
			g.p16(scoreFrames, 0)
			g.showRecords()
		}
	}
	if g.d8(v+keyEscape) != 0 {
		if !g.quit(scrollShow) {
			g.p8(v+attractNow, 1)
		}
		return
	}
	n := g.startKey()
	if n == 0 && g.pressed(keyJoin) {
		n = 1
	}
	if n != 0 {
		g.setState(stateSetup)
		g.p16(v+players, g.d16(v+players)+n)
	}
}

// lastScores shows GAME OVER and the scores of the last game by turns, twice.
func (g *Game) lastScores() {
	const time = 100
	v := g.vars()
	g.run(clearDisplay)
	now := g.d8(v + showScores)
	if now&0x80 != 0 {
		g.print(textGameOver)
	} else {
		n := g.d16(v + playerBit)
		g.playerScore(n, v+records+uint32(n)*recordSize+8)
	}
	left := g.d16(v+attractFor) - 1
	g.p16(v+attractFor, left)
	if left != 0 {
		return
	}
	g.p8(v+showScores, -now)
	if now&0x80 == 0 {
		g.p16(v+playerBit, g.d16(v+playerBit)+1)
		more := g.d16(v+lastPlayer) - 1
		g.p16(v+lastPlayer, more)
		if more == 0 {
			rounds := g.d16(roundsLeft) - 1
			g.p16(roundsLeft, rounds)
			if rounds == 0 {
				g.p8(v+showScores, 0)
				return
			}
			g.p16(v+lastPlayer, g.d16(roundLast))
			g.p16(v+playerBit, 0)
		}
	}
	g.p16(v+attractFor, time)
}

// showRecords shows the high scores, 3 seconds each.
func (g *Game) showRecords() {
	v := g.vars()
	if left := g.d16(scoreFrames); left != 0 {
		g.p16(scoreFrames, left-1)
		if left == 1 {
			n := g.d16(scoreShown) + 1
			g.p16(scoreShown, n)
			if n >= scoreCount {
				g.p8(v+attractNow, 1)
			}
		}
		return
	}
	g.run(clearDisplay)
	n := g.d16(scoreShown)
	g.p8(textRecordNo, '1'+uint8(n))
	e := v + highScores + uint32(n)*scoreSize
	for i := range uint32(3) {
		g.p8(textRecordName+i, g.d8(e+i))
	}
	g.score(smallNumber, e+scoreSize, 320, 2, 1, 1)
	g.print(textRecord)
	g.p16(scoreFrames, g.frames(3))
}

// names puts the scores of a game into the high scores and asks for the names
// (2AA90h).
func (g *Game) names() {
	v := g.vars()
	if m := g.d32(v + namesMusic); m != 0 {
		g.music(m)
	}
	g.run(clearDisplay)
	g.score(bigNumber, g.record()+8, 160, 0, 0, 2)
	g.p16(v+playerBit, 1)
	g.p8(nameFirst, 0)
	for i := range uint32(g.d16(v + players)) {
		rec := v + records + i*recordSize
		high, low := uint16(g.d32(rec)), g.d32(rec+4)
		e, below := v+highScores, scoreCount-1
		for ; below >= 0; below-- {
			if h := g.d16(e + 4); high > h || high == h && low >= g.d32(e+6) {
				g.newScore(e, below, high, low)
				break
			}
			e += scoreSize
		}
		// Without a place, the last name goes behind the table, over
		// variables that the next game sets again, as in the original.
		for j := range uint32(3) {
			g.p8(e+j, g.d8(nameTyped+j))
		}
		g.p16(v+playerBit, g.d16(v+playerBit)+1)
	}
	g.p16(v+lastPlayer, g.d16(v+players))
	g.p16(roundLast, g.d16(v+players))
	g.p16(roundsLeft, 2)
	g.p16(v+players, 0)
	g.p16(v+playerBit, 0)
	g.p8(v+showScores, 0xFF)
	g.p16(v+attractFor, 100)
	g.p8(v+attractNow, 1)
	g.setState(stateAttract)
	g.p8(v+betweenBall, 0)
}

// newScore moves the scores below down and has the player type a name.
func (g *Game) newScore(e uint32, below int, high uint16, low uint32) {
	v := g.vars()
	g.p8(v+newRecord, 0xFF)
	if g.d8(nameFirst) == 0 {
		g.music(g.d32(v + recordMusic))
	}
	g.p8(nameFirst, 0xFF)
	n := uint32(below) * scoreSize
	copy(g.mem[e+scoreSize:][:n], g.mem[e:][:n])
	g.p16(e+4, high)
	g.p32(e+6, low)
	digit := '0' + uint8(g.d16(v+playerBit))
	g.p8(textGotANo, digit)
	g.p8(textEnterNo, digit)
	g.nameWait(g.frames(3))
	g.run(clearDisplay)
	g.print(textGotA)
	g.print(textHighScore)
	g.nameWait(g.frames(3))
	g.typeName()
}

// typeName lets the player type three letters. Enter ends it at once.
func (g *Game) typeName() {
	const letters = 3
	g.p16(nameLength, 0)
	for i := range uint32(letters) {
		g.p8(nameTyped+i, ' ')
	}
	ask := func() {
		g.run(clearDisplay)
		g.print(textEnter)
		g.print(textEnterName)
	}
	ask()
	g.p8(keyTyped, 0)
	for g.d16(nameLength) < letters {
		g.print(textName)
		if n := g.d16(nameLength); g.pressed(keyDelete) && n != 0 {
			g.p16(nameLength, n-1)
			g.p32(regBall, nameTyped)
			g.p8(nameTyped+uint32(n)-1, ' ')
		}
		if g.pressed(launchKey) {
			return
		}
		if c := g.d8(keyTyped); c != 0 {
			if letter := g.d8(nameKeys + uint32(c)); letter&0x80 == 0 {
				n := g.d16(nameLength)
				g.p32(regBall, nameTyped)
				g.p8(nameTyped+uint32(n), letter)
				g.p16(nameLength, n+1)
			}
		}
		g.p8(keyTyped, 0)
		g.nameWait(1)
		ask()
	}
	g.print(textName)
	g.nameWait(g.frames(3))
}

func (g *Game) nameWait(frames uint16) {
	g.p16(nameFrames, frames)
	for ; frames > 0; frames-- {
		g.run(waitFrame, scroll, keysNow, restFlippers)
		g.p16(nameFrames, frames-1)
	}
}
