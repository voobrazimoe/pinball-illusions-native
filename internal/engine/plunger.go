package engine

import (
	"fmt"

	"pinballillusions/internal/dos"
)

// The original launches every ball with the same speed. With plunger=hold in
// settings.ini the speed grows while the control is held, as in Pinball
// Fantasies, and the ball leaves on release.
const plungerKey = "plunger"

const (
	fullPull = 50 // frames to the full speed
	minForce = 0x200
	// maxForce is the least launching speed that acts like the original's:
	// the game limits the ball's speed.
	maxForce = 0x1100
)

// The options screen gets a line for it where the original's is blank.
const (
	optionsRow, optionsLeft, optionsRight = 15, 25, 57

	keyP = 0x19
)

// spring is SetAction for the plunger.
func (e *Engine) spring(down bool) {
	if !e.holdPlunger {
		e.hold(keyEnter, down)
		return
	}
	if down {
		switch e.m.State() {
		case dos.StatePlay, dos.StateServe, dos.StateLost:
			e.pulled, e.pull = true, 0
		default:
			e.hold(keyEnter, true)
		}
		return
	}
	if !e.pulled {
		e.hold(keyEnter, false)
		return
	}
	e.pulled = false
	e.letGo(e.pull, fullPull)
}

// letGo launches the ball at the plunger, if there is one, after it was
// pulled this far.
func (e *Engine) letGo(pull, full int) {
	if !e.m.Waiting() {
		return
	}
	if e.holdPlunger && pull < full {
		e.m.Force = uint16(minForce + (maxForce-minForce)*pull/full)
	}
	e.Key(keyEnter)
}

// fullMouse is how far back the mouse pulls the plunger, and minMouse what is
// not taken for a pull.
const fullMouse, minMouse = 64, 4

// PlungerDelta pulls the plunger with the mouse; forward lets it go.
func (e *Engine) PlungerDelta(d int32) {
	if !e.mousePlunger() {
		e.mouse = mousePull{}
		return
	}
	e.mouse.at = max(0, min(e.mouse.at+int(d), fullMouse))
	e.mouse.back = max(e.mouse.back, e.mouse.at)
	if e.mouse.at == 0 {
		if e.mouse.back >= minMouse {
			e.letGo(e.mouse.back, fullMouse)
		}
		e.mouse.back = 0
	}
}

// PlungerFire is the mouse button: it lets go, or launches like the key when
// the mouse has not pulled.
func (e *Engine) PlungerFire() {
	if !e.mousePlunger() {
		return
	}
	pull := e.mouse.at
	if pull < minMouse {
		pull = fullMouse
	}
	e.letGo(pull, fullMouse)
	e.mouse = mousePull{}
}

type mousePull struct{ at, back int }

func (e *Engine) mousePlunger() bool {
	return !e.ended && e.m.Screen() == dos.Table && e.m.State() == dos.StateServe && e.m.Waiting()
}

// pullPlunger counts the frames that a ball waits at the pulled plunger.
func (e *Engine) pullPlunger() {
	switch {
	case !e.pulled:
	case e.m.Screen() != dos.Table:
		e.pulled = false
	case e.m.Waiting():
		e.pull = min(e.pull+1, fullPull)
	default:
		e.pull = 0
	}
}

func (e *Engine) togglePlunger() {
	e.holdPlunger = !e.holdPlunger
	value := "fixed"
	if e.holdPlunger {
		value = "hold"
	}
	e.set(plungerKey, value)
}

// plungerOption writes the plunger's line on the options screen.
func (e *Engine) plungerOption() {
	value := "FIXED"
	if e.holdPlunger {
		value = "HOLD"
	}
	const width = optionsRight - optionsLeft
	line := fmt.Sprintf("%-*s%s", width-len(value), "PLUNGER (PRESS P)", value)
	e.m.VGA.Print(optionsRow, optionsLeft, line)
}
